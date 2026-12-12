import { expect, test } from "bun:test";
import { studioPictures } from "../src/lib/studio-pictures";
import { studioVideoRequest } from "../src/lib/studio-video";

const twoPass = "ahab-comfy::ahab-video-1";
const fast = "ahab-comfy::ahab-video-2";
const pictures = [{}, {}, {}];
const roles = (text: string) => studioPictures(pictures, text, twoPass, undefined, false).map(i => i.role);

test("resolve numbered references without changing the draft", () => {
    expect(roles("图一作为首帧图生成一段视频，接着摇镜头展示一下花")).toEqual(["first_frame", "reference", "reference"]);
    expect(roles("图 1 做首帧，图 2 只参考服装，图 3 做尾帧")).toEqual(["first_frame", "reference", "last_frame"]);
    expect(roles("尾帧用@图片1，第二张图作为首帧")).toEqual(["last_frame", "first_frame", "reference"]);
    expect(roles("图一不要用作首帧。图二向右看，图三微笑。")).toEqual(["reference", "reference", "reference"]);
    expect(roles("Image 2 as first frame, image 1 as last frame.")).toEqual(["last_frame", "first_frame", "reference"]);
    expect(pictures).toEqual([{}, {}, {}]);
});

test("manual choices, reference-only images and pi-H3 defaults stay distinct", () => {
    expect(studioPictures([{role: "reference"}], "图 1 做首帧", fast, undefined, false)[0].role).toBe("reference");
    expect(studioPictures([{}], "", fast, undefined, false)[0].role).toBe("first_frame");
    expect(studioPictures([{}], "", fast, undefined, true)[0].role).toBe("reference");
    expect(studioPictures([{}], "", fast, '{"2":{"flow":2,"engine":"pika"}}', false)[0].role).toBe("reference");
    expect(studioPictures(pictures, "图一做首帧", "other", undefined, false)).toBe(pictures);
    expect(studioVideoRequest(twoPass, '{"1":{"flow":1,"frames":"guide","mp":1,"style":"action"}}')).toEqual({studioVideo:{flow:1,style:"action",promptMode:"natural"}});
});
