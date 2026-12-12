import { expect, test } from "bun:test";
import { studioInventory } from "../src/lib/studio-models";

test("studio inventory keeps model variants and separates adapters from runnable families", () => {
    const { groups, auxiliary, workflows } = studioInventory({
        diffusion_models: ["minimax/minimax_h3_hybrid_int8.safetensors", "minimax_h3_ref2va_w4a8.safetensors", "qwen_image_2.1_turbo_int8.safetensors", "qwen_image_2.1_base.safetensors", "new-model.safetensors"],
        LLM: ["Qwen3.8-27B-Q4_K_M.gguf", "Qwen3.8-mmproj-BF16.gguf"],
        loras: ["pika_h3.safetensors"],
        workflows: ["视频工作流/视频生成.app.json", "说明.txt"],
    });
    expect(groups.get("video")?.[0].files).toHaveLength(2);
    expect(groups.get("image")?.map((item) => item.name)).toEqual(["Qwen Image 2.1 Turbo", "Qwen Image 2.1"]);
    expect(groups.get("text")).toEqual([{ name: "Qwen3.8-27B", files: ["Qwen3.8-27B-Q4_K_M.gguf"] }]);
    expect(groups.get("other")?.[0].name).toBe("new-model");
    expect(auxiliary.mmproj).toHaveLength(1);
    expect(auxiliary.loras).toHaveLength(1);
    expect(workflows).toEqual(["视频工作流/视频生成"]);
});

test("studio does not fabricate models when ComfyUI has no catalog", () => {
    const { groups, workflows } = studioInventory({});
    expect([...groups.values()].flat()).toHaveLength(0);
    expect(workflows).toHaveLength(0);
});
