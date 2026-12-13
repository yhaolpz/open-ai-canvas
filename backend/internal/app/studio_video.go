package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"yingce/backend/internal/production"
)

type studioVideoOptions struct {
	pictures                                           studioPicturePlan
	PromptMode, Upscale                                string
	Flow                                               int
	Engine, Style, Face, Frames                        string
	Steps, Transition, PiSteps                         int
	Speed                                              *float64
	Seed                                               *uint64
	Scale                                              float64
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

// Picture numbers visible to the user stay in upload order. H3 numbers
// ordinary references densely, and receives anchors on independent inputs.
type studioPicturePlan struct {
	first, last int
	refs        []int
}

func planStudioPictures(in canvasGenerationInput, n, flow int, o studioVideoOptions) (studioPicturePlan, error) {
	p := studioPicturePlan{first: -1, last: -1}
	if len(in.ReferenceImages) != 0 && len(in.ReferenceImages) != n {
		return p, errors.New("视频输入图片数量不一致，请重新选择")
	}
	roles := make([]string, n)
	anyRole := false
	for i, img := range in.ReferenceImages {
		roles[i] = img.Role
		anyRole = anyRole || img.Role != ""
	}
	// Explicit canvas frame slots predate the per-image chooser.
	legacy := o.Frames == "guide" && !anyRole
	if legacy && (n < 1 || n > 2) {
		return p, errors.New("请指定一张首帧和可选的尾帧")
	}
	piDefault := flow == 2 && (o.Engine == "pi" || ((o.Engine == "auto" || o.Engine == "") && n == 1 && len(in.ReferenceVideos)+len(in.ReferenceAudios) == 0))
	if !anyRole && (legacy || piDefault) && n >= 1 {
		roles[0] = "first_frame"
		if n == 2 {
			roles[1] = "last_frame"
		}
	}
	for i, role := range roles {
		switch role {
		case "first_frame":
			if p.first >= 0 {
				return p, fmt.Errorf("图 %d 和图 %d 都是首帧，请只保留一张首帧", p.first+1, i+1)
			}
			p.first = i
		case "last_frame":
			if p.last >= 0 {
				return p, fmt.Errorf("图 %d 和图 %d 都是尾帧，请只保留一张尾帧", p.last+1, i+1)
			}
			p.last = i
		case "", "reference", "reference_image": // 短剧续接时，上一段尾帧也可作为普通参考图。
			p.refs = append(p.refs, i)
		default:
			return p, fmt.Errorf("图 %d 的用途无效", i+1)
		}
	}
	if len(p.refs) > 7 {
		return p, errors.New("普通参考图最多 7 张，首尾帧各 1 张")
	}
	return p, nil
}
func (p studioPicturePlan) bind(g studioGraph, source, vae string, flow int, images [][]any, pi, hasMedia bool) (string, []string, string, error) {
	v := g[source].Inputs
	var tags, notes []string
	// Ref2VA numbers pictures by the order of the image inputs it encodes.
	// Keep that order identical to the composer's, including anchor pictures.
	// AddGuide also constrains the first/last latent, but creates no Picture tag.
	if hasMedia {
		for i, im := range images {
			v[fmt.Sprintf("ref_images.ref_image_%d", i)] = im
			label := fmt.Sprintf("<Picture %d>", i+1)
			tags = append(tags, label)
			if p.first >= 0 || p.last >= 0 {
				role := "普通参考图"
				switch i {
				case p.first:
					role = "首帧"
				case p.last:
					role = "尾帧"
				}
				notes = append(notes, fmt.Sprintf("图 %d 是%s %s", i+1, role, label))
			}
		}
	}
	if p.first < 0 && p.last < 0 {
		if hasMedia {
			return "reference", tags, "", nil
		}
		return "text", nil, "", nil
	}
	mode := "reference"
	if !hasMedia {
		mode = "first"
		if p.first < 0 {
			mode = "last"
		} else if p.last >= 0 {
			mode = "first_last"
		}
		if !pi {
			delete(v, "ref_image_size")
			delete(v, "audio_vae")
			g[source] = studioNode{"MiniMaxH3ImageToVideo", v}
		}
	}
	for _, anchor := range []struct {
		i, frame    int
		input, name string
	}{{p.first, 0, "first_frame", "首帧"}, {p.last, -1, "last_frame", "尾帧"}} {
		if anchor.i < 0 {
			continue
		}
		im := images[anchor.i]
		if !hasMedia {
			note := fmt.Sprintf("图 %d 是%s", anchor.i+1, anchor.name)
			label := fmt.Sprintf("<Picture %d>", len(tags)+1)
			tags = append(tags, label)
			notes = append(notes, note+" "+label)
			if pi {
				scale := sv{"image": im, "width": v["width"], "height": v["height"], "upscale_method": g["59"].Inputs["upscale_method"], "crop": g["59"].Inputs["crop"]}
				id := "59"
				if anchor.frame < 0 {
					id = "60"
				}
				im = g.attach(id, "ImageScale", scale)
			}
			v[anchor.input] = im
			continue
		}
		sample, field := "51", "conditioning"
		switch flow {
		case 1:
			sample, field = "26", "positive"
		case 2:
			sample = "176"
		}
		inputs := g[sample].Inputs
		if inputs[field] == nil {
			return "", nil, "", errors.New("当前工作流缺少首尾帧条件输入")
		}
		inputs[field] = g.attach("guide"+strconv.Itoa(anchor.i), "MiniMaxH3AddGuide", sv{"positive": inputs[field], "latent": wire(source, 1), "frame_idx": anchor.frame, "vae": wire(vae, 0), "image": im})
	}
	return mode, tags, "\n\n本次图片用途已确定，用户描述中的图片编号以此映射为准。" + strings.Join(notes, "。") + "。仅使用实际分配的素材标签。保留画面起止要求，不要输出编号对照表。", nil
}

// 短剧用参考图0标记续接尾帧。内置工作流按实际传图顺序从 1 编号，
// 仅在构图时按媒体 ID 一次性重排，保留编辑器里的原始编号。
func studioDramaVideoPrompt(in canvasGenerationInput) string {
	raw, ok := in.Metadata[dramaReferenceBindingsKey]
	if !ok || len(in.ReferenceImages) == 0 {
		return in.Prompt
	}
	var bindings []dramaReferenceBinding
	data, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(data, &bindings) != nil {
		return in.Prompt
	}
	byID := make(map[string]string, len(in.ReferenceImages))
	for i, img := range in.ReferenceImages {
		if img.ID != "" {
			byID[img.ID] = fmt.Sprintf("参考图%d", i+1)
		}
	}
	replacements := make(map[string]string, len(bindings))
	for _, binding := range bindings {
		if label := byID[binding.MediaID]; label != "" {
			replacements[binding.Label] = label
		}
	}
	if len(replacements) == 0 {
		return in.Prompt
	}
	return production.RewriteReferenceTokens(in.Prompt, replacements)
}

func studioVideoGraph(g studioGraph, pika json.RawMessage, key string, in canvasGenerationInput, files []string) (studioGraph, error) {
	num, _ := strconv.Atoi(strings.TrimPrefix(key, "ahab-video-"))
	nvideo, naudio := len(in.ReferenceVideos), len(in.ReferenceAudios)
	n := len(files) - nvideo - naudio
	if n < 0 || n > 9 || naudio > 3 || nvideo > 3 || in.Mask != nil {
		return nil, errors.New("视频参考上限为 7 张普通参考图、首帧和尾帧各 1 张、3 段视频和 3 段音频")
	}
	var o studioVideoOptions
	if in.Config.StudioVideo != nil && in.Config.StudioVideo.Flow == num {
		o = *in.Config.StudioVideo
	}
	if o.PromptMode != "" && o.PromptMode != "natural" && o.PromptMode != "h3" {
		return nil, errors.New("未知提示词输入方式")
	}
	plan, err := planStudioPictures(in, n, num, o)
	if err != nil {
		return nil, err
	}
	o.pictures = plan
	hasMedia := len(plan.refs)+nvideo+naudio > 0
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
			pi = plan.first >= 0 && !hasMedia
		default:
			return nil, errors.New("未知极速模式")
		}
		if pi {
			if plan.first < 0 || hasMedia {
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
	workWidth, workHeight := width, height
	if in.Config.VQuality != "" && min(width, height) > 768 {
		if num != 1 {
			return nil, errors.New("1080P 和 2K 直出仅支持二采工作流")
		}
		// H3 needs 32-pixel steps. Render 1088 and crop four pixels per side before muxing.
		workWidth, workHeight = (width+31)/32*32, (height+31)/32*32
	}
	for _, node := range g {
		for _, k := range []string{"seed", "noise_seed"} {
			if _, ok := node.Inputs[k]; ok {
				node.Inputs[k] = seed
			}
		}
	}
	v["width"], v["height"], v["length"] = workWidth, workHeight, length
	images := make([][]any, n)

	var firstAudio any
	for i := range images {
		images[i] = g.attach("reference"+strconv.Itoa(i), "LoadImage", sv{"image": files[i]})
	}
	mode, tags, pictureNotes, err := plan.bind(g, source, vid, num, images, pi, hasMedia)
	if err != nil {
		return nil, err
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
	in.Prompt = studioDramaVideoPrompt(in)
	v["prompt"] = in.Prompt
	if studioConvertH3(in) {
		system := in.studioSystem
		if mode == "last" {
			// The optimizer exposes the base document via text, first or first_last.
			mode = "text"
			rule := "L2VA。仅有尾帧。在第一行按官方 L2VA 格式把 <Picture 1> 对齐实际末镜和结束时刻，空一行再写基础三段。"
			if strings.Contains(system, "{{mode_instruction}}") {
				system = strings.ReplaceAll(system, "{{mode_instruction}}", rule)
			} else {
				pictureNotes += "\n" + rule
			}
		}
		style := "文戏"
		if o.Style == "action" {
			style = "武戏"
		}
		model := g.attach("qwen", "ShortDramaQwenGGUFLoader", sv{"model_name": "Qwen3.8-27B-Q4_K_M.gguf", "mmproj_name": "Qwen3.8-mmproj-BF16.gguf"})
		opt := g.attach("optimize", "ShortDramaH3Optimize", sv{"model": model, "natural_prompt": in.Prompt, "style": style, "mode": mode, "duration": float64(length) / 24, "reference_tags": strings.Join(tags, " "), "visual_style": "follow-description", "use_shot_style": false})
		if system != "" || pictureNotes != "" {
			g["optimize"].Inputs["system_prompt"] = system + pictureNotes
		}
		v["prompt"] = g.attach("h3prompt", "ShortDramaH3Prompt", sv{"h3_prompt": "", "optimized_prompt": opt, "realism": (num == 1 || num == 3) && o.realism(num == 1)})
	}
	if num == 1 {
		if err := g.twoPass(o, images, firstAudio, len(files) > 0); err != nil {
			return nil, err
		}
		if workWidth != width || workHeight != height {
			out := g[output].Inputs
			out["images"] = g.attach("crop", "ImageCrop", sv{"image": out["images"], "width": width, "height": height, "x": (workWidth - width) / 2, "y": (workHeight - height) / 2})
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
		for j, i := range o.pictures.refs {
			refine[fmt.Sprintf("ref_image_%d", j+1)] = images[i]
		}
		if i := o.pictures.first; i >= 0 && i < len(images) {
			refine["first_image"] = images[i]
		}
		if i := o.pictures.last; i >= 0 && i < len(images) {
			refine["last_image"] = images[i]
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
