package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type studioVideoOptions struct {
	PromptMode, Upscale                                string
	Flow                                               int
	Engine, Style, Face, Frames                        string
	Steps, Transition, PiSteps                         int
	Speed                                              *float64
	Seed                                               *uint64
	MP, Scale                                          float64
	Realism                                            *bool
	Cinematic, Mystic, Motion, Drive, Tiling, Optimize bool
}
type sv = map[string]any

func wire(id string, slot int) []any { return []any{id, slot} }
func (g studioGraph) attach(id, class string, v sv) []any {
	g[id] = studioNode{class, v}
	return wire(id, 0)
}
func (g studioGraph) action(model any, opts studioVideoOptions) any {
	if opts.Style != "action" {
		return model
	}
	speed := 3.0
	if opts.Speed != nil {
		speed = *opts.Speed
	}
	for i, w := range []struct {
		name   string
		weight float64
	}{{"H3_Combat_V2", .65}, {"Motion_Repair_V2", .35}, {"H3_Fight_Flow_V2", .35}, {"motion_speed_slider_mmh3_v1.1", speed}} {
		model = g.attach(strconv.Itoa(9+i), "LoraLoaderModelOnly", sv{"model": model, "lora_name": w.name + ".safetensors", "strength_model": w.weight})
	}
	return model
}
func studioVideoGraph(g studioGraph, pika json.RawMessage, key string, in canvasGenerationInput, files []string) (studioGraph, error) {
	num, _ := strconv.Atoi(strings.TrimPrefix(key, "ahab-video-"))
	nvideo, naudio := len(in.ReferenceVideos), len(in.ReferenceAudios)
	n := len(files) - nvideo - naudio
	if n < 0 || n > 7 || naudio > 3 || nvideo > 3 || in.Mask != nil {
		return nil, errors.New("视频参考上限为 7 张图片、3 段视频和 3 段音频")
	}
	var o studioVideoOptions
	if in.Config.StudioVideo != nil && in.Config.StudioVideo.Flow == num {
		o = *in.Config.StudioVideo
	}
	if o.PromptMode != "" && o.PromptMode != "natural" && o.PromptMode != "h3" {
		return nil, errors.New("未知提示词输入方式")
	}
	if o.Frames == "guide" && num == 2 && o.Engine == "pika" {
		return nil, errors.New("首尾帧请选择 pi-H3，多参考请选择 Pika")
	}
	if o.Speed != nil && (*o.Speed < -10 || *o.Speed > 10) {
		return nil, errors.New("动作速度应为 -10 至 10")
	}
	if o.Style != "" && o.Style != "dialogue" && o.Style != "action" {
		return nil, errors.New("未知镜头类型")
	}
	sec, err := strconv.Atoi(strings.TrimSuffix(firstNonEmpty(in.Config.VideoSeconds, "15"), "s"))
	if err != nil || (sec != 5 && sec != 10 && sec != 15) {
		return nil, errors.New("工作流支持 5、10 或 15 秒")
	}
	length := 5 + 17*((sec*24-5+16)/17)
	seed := studioSeed()
	if o.Seed != nil {
		seed = *o.Seed
	}
	pi := false
	if num == 2 {
		switch o.Engine {
		case "pi":
			pi = true
		case "pika":
		case "", "auto":
			pi = o.Frames == "guide" || (n == 1 && nvideo+naudio == 0)
		default:
			return nil, errors.New("未知极速模式")
		}
		if pi {
			if n < 1 || n > 2 || nvideo+naudio != 0 {
				return nil, errors.New("pi-H3 请提供首帧和可选尾帧，多参考请选择 Pika")
			}
			steps := o.PiSteps
			if steps == 0 {
				steps = 2
			}
			if steps != 2 && steps != 4 {
				return nil, errors.New("pi-H3 请选 2 或 4 步")
			}
			g["50"].Inputs["steps"] = steps
			g["58"].Inputs["steps"] = steps
			g["61"].Inputs["adapter_name"] = fmt.Sprintf("pi_h3_1_5_%dstep_dwd_adapter_int8_convrot.safetensors", steps)
			g["57"].Inputs["model"] = g.action(wire("61", 0), o)
		} else {
			g = nil
			if err := json.Unmarshal(pika, &g); err != nil || g["172"].Inputs == nil {
				return nil, errors.New("Pika 工作流未就绪")
			}
			if g["189"].Inputs != nil {
				g["189"].Inputs["model"] = g.action(wire("174", 0), o)
			}
		}
	}
	vid, source, output := "44", "72", "56"
	switch {
	case num == 1:
		vid, source, output = "2", "20", "29"
	case pi:
		source = "48"
	case num == 2:
		source, output = "172", "188"
	}
	v := g[source].Inputs
	if v == nil {
		return nil, errors.New("视频工作流输入未就绪")
	}
	width, height := studioDimensions(v, in)
	if o.MP != 0 {
		maxMP := 16.0
		if num == 3 {
			maxMP = 1
		}
		if num == 4 {
			maxMP = 1
		}
		if o.MP < .1 || o.MP > maxMP {
			return nil, fmt.Errorf("当前工作流支持 0.1 到 %g MP", maxMP)
		}
		var x, y int
		if _, e := fmt.Sscanf(in.Config.Size, "%d:%d", &x, &y); e != nil || x <= 0 || x > 100 || y <= 0 || y > 100 {
			x, y = 16, 9
		}
		scale := math.Sqrt(o.MP*1024*1024/float64(x*y)) / 32
		width = int(math.RoundToEven(float64(x)*scale)) * 32
		height = int(math.RoundToEven(float64(y)*scale)) * 32
	}
	for _, node := range g {
		for _, k := range []string{"seed", "noise_seed"} {
			if _, ok := node.Inputs[k]; ok {
				node.Inputs[k] = seed
			}
		}
	}
	v["width"], v["height"], v["length"] = width, height, length
	images := make([][]any, n)
	tags := []string{}
	var firstAudio any
	for i := range images {
		images[i] = g.attach("reference"+strconv.Itoa(i), "LoadImage", sv{"image": files[i]})
	}
	mode := "text"
	if len(files) > 0 {
		mode = "reference"
	}
	frames := pi || o.Frames == "guide"
	if frames && (n < 1 || n > 2) {
		return nil, errors.New("首尾帧模式请放入一至两张图片")
	}
	if frames {
		mode = "first"
		if n == 2 {
			mode = "first_last"
		}
	}
	for i, link := range images {
		if pi {
			scale := g["59"].Inputs
			scale["width"], scale["height"] = width, height
			if i == 1 {
				scale2 := sv{}
				for k, val := range scale {
					scale2[k] = val
				}
				scale2["image"] = link
				v["last_frame"] = g.attach("60", "ImageScale", scale2)
			}
			continue
		}
		if frames {
			idx := 0
			if i == 1 {
				idx = -1
			}
			sample, field := g["26"].Inputs, "positive"
			if num > 2 {
				sample, field = g["51"].Inputs, "conditioning"
			}
			sample[field] = g.attach("guide"+strconv.Itoa(i), "MiniMaxH3AddGuide", sv{"positive": sample[field], "latent": wire(source, 1), "frame_idx": idx, "vae": wire(vid, 0), "image": link})
			continue
		}
		v[fmt.Sprintf("ref_images.ref_image_%d", i)] = link
		tags = append(tags, fmt.Sprintf("<Picture %d>", i+1))
	}
	for i := 0; i < nvideo; i++ {
		s := strconv.Itoa(i)
		video := g.attach("movie"+s, "ShortDramaVideoInput", sv{"file": files[n+i], "operation": "reference", "start": 0, "duration": 0, "scale": 1, "fps": 24, "interpolation": "repeat", "encoder": "lanczos"})
		id := "components" + s
		v["ref_videos.ref_video_"+s] = g.attach(id, "GetVideoComponents", sv{"video": video})
		if num >= 2 {
			v["ref_video_audios.ref_video_audio_"+s] = wire(id, 1)
		}
		tags = append(tags, fmt.Sprintf("<Video %d>", i+1))
	}
	for i := 0; i < naudio; i++ {
		s := strconv.Itoa(i)
		audio := g.attach("audio"+s, "LoadAudio", sv{"audio": files[n+nvideo+i]})
		if i == 0 && (num == 1 || num == 3) && o.Drive {
			audio = g.attach("trim", "TrimAudioDuration", sv{"audio": audio, "start_index": 0, "duration": sec})
			firstAudio = audio
		}
		v["ref_audios.ref_audio_"+s] = audio
		tags = append(tags, fmt.Sprintf("<Audio %d>", i+1))
	}
	v["prompt"] = in.Prompt
	if studioConvertH3(in) {
		style := "文戏"
		if o.Style == "action" {
			style = "武戏"
		}
		model := g.attach("qwen", "ShortDramaQwenGGUFLoader", sv{"model_name": "Qwen3.8-27B-Q4_K_M.gguf", "mmproj_name": "Qwen3.8-mmproj-BF16.gguf"})
		opt := g.attach("optimize", "ShortDramaH3Optimize", sv{"model": model, "natural_prompt": in.Prompt, "style": style, "mode": mode, "duration": float64(length) / 24, "reference_tags": strings.Join(tags, " "), "visual_style": "follow-description", "use_shot_style": false})
		if in.studioSystem != "" {
			g["optimize"].Inputs["system_prompt"] = in.studioSystem
		}
		v["prompt"] = g.attach("h3prompt", "ShortDramaH3Prompt", sv{"h3_prompt": "", "optimized_prompt": opt, "realism": (num == 1 || num == 3) && o.realism(num == 1)})
	}
	if num == 1 {
		if err := g.twoPass(o, images, firstAudio, len(files) > 0); err != nil {
			return nil, err
		}
	}
	if num == 3 || num == 4 {
		if err := g.singlePass(num, o, images, firstAudio, len(files) > 0); err != nil {
			return nil, err
		}
	}
	if strings.EqualFold(in.Config.VideoGenerateAudio, "false") {
		delete(g[output].Inputs, "audio")
	}
	if num == 3 && o.Upscale != "" && o.Upscale != "none" {
		if err := g.upscaleVideo(o.Upscale); err != nil {
			return nil, err
		}
	}
	return g, nil
}

func (g studioGraph) twoPass(o studioVideoOptions, images [][]any, audio any, hasRefs bool) error {
	if o.Steps == 0 {
		o.Steps = 10
	}
	if o.Transition == 0 {
		o.Transition = min(6, o.Steps-1)
	}
	if o.Scale == 0 {
		o.Scale = .6
	}
	if o.Steps < 2 || o.Steps > 100 || o.Transition < 1 || o.Transition >= o.Steps || o.Scale < .25 || o.Scale > 1 {
		return errors.New("请检查总步数、一采步数和一采比例")
	}
	g.studioLook(o, hasRefs, "5", "7", "13")
	schedule, sample, out := g["24"].Inputs, g["26"].Inputs, g["29"].Inputs
	schedule["steps"] = o.Steps
	sample["transition_step"] = o.Transition
	sample["lowres_scale"] = o.Scale
	sample["highres_tiling"] = o.Tiling
	if o.Motion {
		sample["sigmas"] = g.attach("motion", "ShortDramaH3MotionRefine", sv{"sigmas": wire("24", 0), "transition_step": o.Transition})
	}
	if o.Drive {
		if audio == nil {
			return errors.New("开启参考音频驱动口型时，请添加一段参考音频")
		}
		link := g.attach("lock", "MiniMaxH3NativeAudioLockV15", sv{"model": wire("17", 0), "av_latent": wire("20", 1), "audio_vae": wire("3", 0), "audio": audio})
		schedule["model"] = link
		sample["model"] = link
		sample["latent_image"] = wire("lock", 1)
		out["audio"] = wire("lock", 2)
	}
	return g.studioFace(o, images, out, "5", "1", "2", "3")
}

func (o studioVideoOptions) realism(fallback bool) bool {
	if o.Realism == nil {
		return fallback
	}
	return *o.Realism
}

func (g studioGraph) studioLook(o studioVideoOptions, hasRefs bool, base, real, target string) {
	var model any = wire(base, 0)
	if o.Cinematic {
		model = g.attach("6", "LoraLoaderModelOnly", sv{"model": model, "lora_name": "H3电影感V2.0.safetensors", "strength_model": .5})
	}
	if o.realism(base == "5") {
		g[real].Inputs["model"] = model
		model = wire(real, 0)
	} else {
		delete(g, real)
	}
	if o.Mystic {
		name := "MysticXXX_MMH3-V5"
		if hasRefs {
			name += "-ref2va"
		}
		model = g.attach("8", "LoraLoaderModelOnly", sv{"model": model, "lora_name": name + ".safetensors", "strength_model": .35})
	}
	g[target].Inputs["model"] = g.action(model, o)
}

func (g studioGraph) studioFace(o studioVideoOptions, images [][]any, out sv, model, clip, vae, audioVAE string) error {
	if o.Face != "" && o.Face != "off" {
		if o.Face != "fast" && o.Face != "quality" {
			return errors.New("请选择人脸细化或人脸重绘")
		}
		refine := sv{"enabled": true, "face_refine_mode": o.Face, "images": out["images"], "model": wire(model, 0), "clip": wire(clip, 0), "vae": wire(vae, 0), "audio": out["audio"], "audio_vae": wire(audioVAE, 0)}
		for i, im := range images {
			field := fmt.Sprintf("ref_image_%d", i+1)
			if o.Frames == "guide" {
				field = []string{"first_image", "last_image"}[i]
			}
			refine[field] = im
		}
		out["images"] = g.attach("36", "AhabH3MultiFaceRefine", refine)
	}
	return nil
}

func (g studioGraph) singlePass(num int, o studioVideoOptions, images [][]any, audio any, hasRefs bool) error {
	schedule, sample, out := g["50"].Inputs, g["53"].Inputs, g["56"].Inputs
	if o.Steps == 0 {
		o.Steps = 20
		if num == 4 {
			o.Steps = 12
		}
	}
	if o.Steps < 2 || o.Steps > 100 {
		return errors.New("总步数应在 2 到 100 之间")
	}
	schedule["steps"] = o.Steps
	if num == 4 {
		return nil
	}
	g.studioLook(o, hasRefs, "47", "142", "148")
	if o.Motion {
		sample["sigmas"] = g.attach("motion", "ShortDramaH3MotionRefine", sv{"sigmas": wire("50", 0), "transition_step": min(6, o.Steps-1), "preserve_steps": true})
	}
	if o.Drive {
		if audio == nil {
			return errors.New("开启参考音频驱动口型时，请添加一段参考音频")
		}
		link := g.attach("lock", "MiniMaxH3NativeAudioLockV15", sv{"model": wire("94", 0), "av_latent": wire("72", 1), "audio_vae": wire("45", 0), "audio": audio})
		schedule["model"], g["51"].Inputs["model"] = link, link
		sample["latent_image"] = wire("lock", 1)
		out["audio"] = wire("lock", 2)
	}
	return g.studioFace(o, images, out, "47", "43", "44", "45")
}
