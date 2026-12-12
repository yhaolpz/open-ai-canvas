package handler

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestStudioChunksCheckPositionAndRetry(t *testing.T) {
	dir := t.TempDir()
	id := "00112233445566778899aabbccddeeff"
	path := migrationUploadPath(dir, "a", id)
	if path == "" || filepath.Dir(path) != dir || path == migrationUploadPath(dir, "b", id) || migrationUploadPath(dir, "a", "../other") != "" {
		t.Fatal("unexpected transfer scope")
	}
	send := func(data []byte, off int64, status int) {
		t.Helper()
		r := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(r)
		c.Request = httptest.NewRequest("POST", "/", bytes.NewReader(data))
		c.Request.Header.Set("X-Ahab-Offset", strconv.FormatInt(off, 10))
		appendMigrationChunk(c, path, migrationChunk+1)
		if r.Code != status {
			t.Fatalf("offset %d: got %d, want %d", off, r.Code, status)
		}
	}
	send([]byte("b"), migrationChunk, 409)
	first := bytes.Repeat([]byte("a"), int(migrationChunk))
	send(first, 0, 200)
	send(first, 0, 200)
	send(make([]byte, migrationChunk), 0, 409)
	send([]byte("bc"), migrationChunk, 400)
	send([]byte("b"), migrationChunk, 200)
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, append(first, 'b')) {
		t.Fatal("retry changed file")
	}
}
