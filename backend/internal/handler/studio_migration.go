package handler

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

//go:embed studio_archive.py
var studioArchive string

const migrationChunk int64 = 4 << 20
const migrationLimit int64 = 31 << 30

// An upload ID is random and bound to the signed-in owner. No paths come from the client.
func migrationUploadPath(dir, user, id string) string {
	raw, err := hex.DecodeString(id)
	if err != nil || len(raw) != 16 {
		return ""
	}
	h := sha256.Sum256([]byte(user + "\x00" + id))
	return filepath.Join(dir, ".studio-upload-"+hex.EncodeToString(h[:])+".part")
}

func reapMigrationUploads(dir string) {
	if !filepath.IsAbs(dir) {
		return
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".studio-upload-*.part"))
	for _, name := range matches {
		st, err := os.Lstat(name)
		if err == nil && st.Mode().IsRegular() && time.Since(st.ModTime()) > time.Hour {
			_ = os.Remove(name)
		}
	}
}

// Retry the same range if its acknowledgement was lost. Never append it twice.
func appendMigrationChunk(c *gin.Context, name string, total int64) {
	offset, err := strconv.ParseInt(c.GetHeader("X-Ahab-Offset"), 10, 64)
	if err != nil || offset < 0 || offset >= total || offset%migrationChunk != 0 {
		c.JSON(400, gin.H{"error": "分块位置错误"})
		return
	}
	n := min(migrationChunk, total-offset)
	chunk, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, n))
	if err != nil || int64(len(chunk)) != n {
		c.JSON(400, gin.H{"error": "分块传输不完整"})
		return
	}
	info, err := os.Lstat(name)
	flags := os.O_RDWR
	if os.IsNotExist(err) && offset == 0 {
		flags |= os.O_CREATE | os.O_EXCL
	} else if err != nil || !info.Mode().IsRegular() || (info.Size() != offset && info.Size() != offset+n) {
		c.JSON(409, gin.H{"error": "分块不连续，请重新选择文件"})
		return
	}
	f, err := os.OpenFile(name, flags, 0600)
	if err != nil {
		c.JSON(500, gin.H{"error": "无法写入临时文件"})
		return
	}
	defer f.Close()
	if info != nil && info.Size() == offset+n {
		prev := make([]byte, n)
		if _, err = f.ReadAt(prev, offset); err != nil || !bytes.Equal(prev, chunk) {
			c.JSON(409, gin.H{"error": "分块内容不一致"})
			return
		}
	} else if _, err = f.WriteAt(chunk, offset); err != nil {
		_ = f.Truncate(offset)
		c.JSON(500, gin.H{"error": "写入失败，请检查磁盘空间"})
		return
	}
	c.JSON(200, gin.H{"received": offset + n})
}

// This API exists only behind the authenticated single-owner studio gateway.
func RegisterStudioMigration(api *gin.RouterGroup, svc *service.Service) {
	busy := make(chan struct{}, 1)
	dir := os.Getenv("CANVAS_BACKEND_DATA_DIR")
	reapMigrationUploads(dir)
	go func() {
		for range time.Tick(15 * time.Minute) {
			select {
			case busy <- struct{}{}:
				reapMigrationUploads(dir)
				<-busy
			default:
			}
		}
	}()
	for _, m := range []string{"export", "preview", "import", "upload", "discard"} {
		mode := m
		api.POST("/studio/migration/"+mode, func(c *gin.Context) {
			c.Header("Cache-Control", "no-store")
			fail := func(status int, msg string) { c.JSON(status, gin.H{"error": msg}) }
			actor, err := svc.CurrentUser(c.GetString(studioSessionKey))
			if err != nil || actor == nil || actor.ID == "" || c.GetHeader("X-Ahab-Migration") != "1" {
				fail(403, "请从创作台设置中打开数据迁移")
				return
			}
			if !filepath.IsAbs(dir) || os.Getenv("CANVAS_DATABASE_DRIVER") != "sqlite" {
				fail(503, "数据迁移需要本机 SQLite 数据目录")
				return
			}
			select {
			case busy <- struct{}{}:
				defer func() { <-busy }()
			default:
				fail(409, "有其他迁移正在运行，请稍后重试")
				return
			}
			staged := c.GetHeader("X-Ahab-Transfer") != ""
			keep := false
			var file *os.File
			if staged {
				name := migrationUploadPath(dir, actor.ID, c.GetHeader("X-Ahab-Transfer"))
				if name == "" || mode == "export" {
					fail(400, "无效的传输标识")
					return
				}
				if mode == "discard" {
					os.Remove(name)
					c.Status(204)
					return
				}
				size, parseErr := strconv.ParseInt(c.GetHeader("X-Ahab-Size"), 10, 64)
				if parseErr != nil || size <= 0 || size > migrationLimit {
					fail(400, "文件为空或过大")
					return
				}
				if mode == "upload" {
					appendMigrationChunk(c, name, size)
					return
				}
				st, statErr := os.Lstat(name)
				if statErr != nil || !st.Mode().IsRegular() || st.Size() != size {
					fail(409, "上传不完整或已过期，请重新选择文件")
					return
				}
				file, err = os.Open(name)
			} else {
				if mode == "upload" || mode == "discard" {
					fail(400, "缺少传输标识")
					return
				}
				file, err = os.CreateTemp(dir, ".studio-migration-*.zip")
			}
			if err != nil {
				fail(500, "无法打开临时文件，请检查磁盘空间")
				return
			}
			defer func() {
				if !keep {
					_ = os.Remove(file.Name())
				}
			}()
			defer file.Close()
			args := []string{"-I", "-c", studioArchive, mode, dir, actor.ID, file.Name()}
			var hash string
			if mode == "export" {
				c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
				var payload struct{ Groups []string }
				if c.ShouldBindJSON(&payload) != nil || len(payload.Groups) == 0 || len(payload.Groups) > 8 {
					fail(400, "请选择导出范围")
					return
				}
				args = append(args, payload.Groups...)
			} else {
				if c.ContentType() != "application/zip" {
					fail(400, "请选择 ZIP 文件")
					return
				}
				h := sha256.New()
				if staged {
					_, err = io.Copy(h, file)
				} else {
					_, err = io.Copy(io.MultiWriter(file, h), http.MaxBytesReader(c.Writer, c.Request.Body, migrationLimit))
				}
				if err != nil {
					fail(400, "上传不完整，请检查压缩包和磁盘容量")
					return
				}
				hash = hex.EncodeToString(h.Sum(nil))
				if mode == "import" && hash != c.GetHeader("X-Ahab-Verified") {
					fail(409, "文件已更改，请重新校验")
					return
				}
			}
			if file.Close() != nil {
				fail(500, "无法保存临时文件")
				return
			}
			// Allow a started import to commit or roll back cleanly even on disconnect.
			cmd := exec.Command("python3", args...)
			if mode != "import" {
				cmd = exec.CommandContext(c.Request.Context(), "python3", args...)
			}
			out, runErr := cmd.Output()
			result := gin.H{}
			if json.Unmarshal(out, &result) != nil {
				fail(500, "迁移服务未完成，请检查磁盘和运行环境")
				return
			}
			if runErr != nil {
				c.JSON(422, result)
				return
			}
			if mode == "export" {
				c.FileAttachment(file.Name(), "Ahab-Studio-"+time.Now().Format("20060102-150405")+".zip")
				return
			}
			keep = staged && mode == "preview" && (result["added"] != float64(0) || result["newFiles"] != float64(0))
			result["hash"] = hash
			c.JSON(200, result)
		})
	}
}
