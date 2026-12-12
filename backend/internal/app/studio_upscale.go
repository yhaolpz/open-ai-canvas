package app

import "errors"

// Keep the existing CreateVideo wiring so the video retains its original FPS
// and optional audio, without encoding an intermediate clip.
func (g studioGraph) upscaleVideo(method string) error {
	out := g["56"].Inputs
	frames := out["images"]
	sample := func(model, positive, negative, latent any, seed int64) any {
		return g.attach("upSample", "KSampler", sv{"model": model, "positive": positive, "negative": negative, "latent_image": latent, "seed": seed, "steps": 1, "cfg": 1.0, "sampler_name": "euler", "scheduler": "simple", "denoise": 1.0})
	}
	switch method {
	case "relay":
		model := g.attach("upModel", "UNETLoader", sv{"unet_name": "relayvsr_x2_lightx2v_int8_convrot.safetensors", "weight_dtype": "default"})
		vae := g.attach("upVAE", "VAELoader", sv{"vae_name": "relayvsr_flash_vae_x2_fp32.safetensors"})
		pos := g.attach("upCond", "RelayVSRConditioning", sv{"model": model, "images": frames})
		result := sample(model, pos, pos, wire("upCond", 1), 42)
		out["images"] = g.attach("upDecode", "VSRDecode", sv{"vae": vae, "samples": result, "images": frames, "detail": 1.0})
	case "seed":
		model := g.attach("upModel", "UNETLoader", sv{"unet_name": "seedvr2_3b_int8_convrot.safetensors", "weight_dtype": "default"})
		vae := g.attach("upVAE", "VAELoader", sv{"vae_name": "seedvr2_ema_vae_fp16.safetensors"})
		resized := g.attach("upResize", "ResizeImageMaskNode", sv{"input": frames, "resize_type": "scale by multiplier", "resize_type.multiplier": 2.0, "scale_method": "lanczos"})
		pre := g.attach("upPre", "SeedVR2Preprocess", sv{"resized_images": resized})
		enc := g.attach("upEncode", "VAEEncodeTiled", sv{"pixels": pre, "vae": vae, "tile_size": 512, "overlap": 128, "temporal_size": 64, "temporal_overlap": 8})
		parts := g.attach("upChunks", "SeedVR2TemporalChunk", sv{"latent": enc, "temporal_overlap": 2, "chunking_mode": "manual", "chunking_mode.frames_per_chunk": 33})
		pos := g.attach("upCond", "SeedVR2Conditioning", sv{"model": model, "vae_conditioning": parts})
		result := sample(model, pos, wire("upCond", 1), parts, 959948902156062)
		joined := g.attach("upMerge", "SeedVR2TemporalMerge", sv{"latents": result, "temporal_overlap": wire("upChunks", 1)})
		decoded := g.attach("upDecode", "VAEDecodeTiled", sv{"samples": joined, "vae": vae, "tile_size": 512, "overlap": 128, "temporal_size": 64, "temporal_overlap": 8})
		out["images"] = g.attach("upFinish", "AhabSeedVR2Fidelity", sv{"images": decoded, "original_resized_images": resized, "color_correction_method": "wavelet", "restoration_strength": 0.35})
	default:
		return errors.New("请选择不放大、RelayVSR 或 SeedVR2")
	}
	return nil
}
