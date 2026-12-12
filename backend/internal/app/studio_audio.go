package app

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net/http"
	"strings"
)

// Upload with a generated filename. Never use a client path as a node input.
func studioMediaExt(kind, declared string, data []byte) string {
	detected := http.DetectContentType(data)
	switch kind {
	case "image":
		return map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp"}[detected]
	case "audio":
		if bytes.HasPrefix(data, []byte("fLaC")) {
			return "flac"
		}
		if len(data) > 1 && data[0] == 255 && data[1]&224 == 224 {
			return "mp3"
		}
		if len(data) > 12 && string(data[4:8]) == "ftyp" && strings.HasPrefix(declared, "audio/") {
			return "m4a"
		}
		if detected == "video/webm" && strings.HasPrefix(declared, "audio/") {
			return "webm"
		}
		return map[string]string{"audio/wave": "wav", "audio/x-wav": "wav", "audio/wav": "wav", "audio/mpeg": "mp3", "application/ogg": "ogg"}[detected]
	case "video":
		if len(data) > 12 && string(data[4:8]) == "ftyp" {
			if string(data[8:12]) == "qt  " {
				return "mov"
			}
			return "mp4"
		}
		if detected == "video/webm" {
			return "webm"
		}
	}
	return ""
}
func studioSeed() uint64 {
	var x [8]byte
	_, _ = rand.Read(x[:])
	return binary.LittleEndian.Uint64(x[:]) >> 12
}
func studioAudioGraph(g studioGraph, key string, in canvasGenerationInput, files []string) (studioGraph, error) {
	if in.Mask != nil || len(in.ReferenceImages)+len(in.ReferenceVideos) > 0 {
		return nil, errors.New("音频工作流仅接收文字和音频")
	}
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		return nil, errors.New("请填写音乐描述或朗读文本")
	}
	switch key {
	case "ahab-audio-1":
		if len(files) != 0 {
			return nil, errors.New("文生音乐请只输入音乐描述和歌词")
		}
		seed := studioSeed()
		g["9"].Inputs["seed"] = seed
		v := g["13"].Inputs
		v["seed"] = seed
		v["caption"] = prompt
		v["lyrics"] = strings.TrimSpace(in.Config.AudioInstructions)
	case "ahab-audio-2":
		if len(files) != 1 || len(in.ReferenceAudios) != 1 {
			return nil, errors.New("音色克隆需要连接一段已获授权的参考音频")
		}
		g["1"].Inputs["audio"] = files[0]
		g["2"].Inputs["text"] = prompt
		g["2"].Inputs["reference_text"] = strings.TrimSpace(in.Config.AudioInstructions)
	default:
		return nil, errors.New("未知音频工作流")
	}
	return g, nil
}
