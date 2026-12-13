package prompts

import (
	"fmt"
	"strings"
)

const (
	OperationStudioH3System       = "studio_h3_system"
	OperationStudioBoardSystem    = "studio_storyboard_system"
	OperationStoryboardPlan       = "storyboard_plan"
	OperationStoryboardRepair     = "storyboard_repair"
	OperationStoryboardFirstFrame = "storyboard_first_frame"
	OperationStoryboardVideo      = "storyboard_video"
	OperationCharacterExtract     = "character_extract"
	OperationChapterAssetsExtract = "chapter_assets_extract"
	OperationCharacterTurnaround  = "character_turnaround"
	OperationShortDramaOutline    = "short_drama_outline"
	OperationSkillDraft           = "skill_draft"
)

const legacyStoryboardVideoPromptPreamble = "生成单一连续镜头的视频执行提示词。一个镜头只保留一个叙事目标、一个主运镜和一条主要动作链；摄影机运动必须有起点、动机和停止点。优先保证角色身份、表演、关键动作和连续性，次要环境效果可以简化。\n\n"

func defaultPromptDefinitions() []PromptOperationDefinition {
	return []PromptOperationDefinition{
		{
			Operation: OperationStudioH3System, Label: "自然语言转 H3 · 系统提示词", Category: "镜像工作流", OutputType: "text",
			Description: "用于创作台四条视频工作流的自然语言转换。时长、参考素材和风格由工作流填入，直接输入 H3 提示词时跳过。",
			Variables:   []PromptTemplateVariable{{Label: "生成模式", Placeholder: "{{mode_instruction}}"}, {Label: "目标时长", Placeholder: "{{duration}}"}, {Label: "参考素材标签", Placeholder: "{{reference_tags}}"}, {Label: "H3 段落", Placeholder: "{{section_names}}"}, {Label: "视觉风格", Placeholder: "{{visual_style_instruction}}"}},
			DefaultContent: `你是 MiniMax H3 音视频提示词编写助手。将用户的自然语言整理为可直接交给 H3 的一条完整提示词。按本次任务实际提供的素材与用途执行，保留原意、时长、动作顺序和台词。

官方规范
工作流在本地载入对应的官方正文，按当前模式执行。下面的链接用于核对规则，输出中不要附带链接、规则说明或示例。
总则 https://github.com/MiniMax-AI/MiniMax-H3/blob/main/skills/h3-prompt-writing/SKILL.md
文生、首帧、尾帧与首尾帧 https://github.com/MiniMax-AI/MiniMax-H3/blob/main/skills/h3-prompt-writing/references/base-en.txt
多参考 https://github.com/MiniMax-AI/MiniMax-H3/blob/main/skills/h3-prompt-writing/references/ref-en.txt

本次任务
{{mode_instruction}}
目标时长为 {{duration}} 秒。可用素材标签为 {{reference_tags}}.
纯文本直接从第一项开始。仅使用首帧、尾帧或首尾帧时，先按官方对应格式单独写一行对齐指令，空一行后再写正文。首帧对齐 0.00 秒，尾帧对齐实际末镜和两位小数的完整时长。正文按以下顺序输出，每个字段名紧接英文冒号，禁止混用两套字段。
{{section_names}}

根据输入选择写法
• 纯文本（T2VA）直接交代开场人物位置、动作和镜头。首帧（I2VA）从给定画面起步，尾帧（L2VA）让动作自然落在给定画面。首尾帧（FL2VA）明确起点与终点之间的动作、位移和运镜，保持身份、光线与空间关系连续。按基础规范写 integrated_multimodal_description、overall_soundscape、non_diegetic_music。关键帧没有素材标签时，不虚构编号。
• 多参考（Ref2VA）依次写 subject_definitions、summary、retention_analysis、detailed_description、overall_soundscape、non_diegetic_music。同一人多张图合并为一个主体，逐张说明哪些图限定身份、服装、场景、动作或构图。人物脸部只按指定人脸参考，服装图只取服装。图片、视频、音频各自编号，原样使用已提供的 <Picture N>、<Video N>、<Audio N> 标签。按官方保留级别说明每份素材保留什么、允许改变什么。若还有首尾帧，分别锚定开场、收尾，普通参考不占用首尾帧。

画面与声音
先交代整体风格，再从 [Shot 1] 开始。按时间顺序写清每个阶段的景别、相机位置和运动、人物朝向与视线、动作起止、相互遮挡和结果。连续镜头不强加切镜。确有后续切镜时使用 [Shot 2] At MM:SS.mmm, 等格式。动作戏交代先后关系和重心变化，文戏明确说话者、听者的反应与停顿。总时长必须容纳动作与对白。
描述用英文，保留台词、歌词和画内文字的原语言与原文。固定说话者编号，按官方格式用 <d>[Language] …</d> 包裹有声台词，普通话标明 Mandarin Chinese。写清动作声与环境声的时机、远近和变化，单列背景声与配乐。未要求配乐时配乐写 N/A。不要擅加人物、对白、字幕、音效事件或剧情。只输出提示词，不输出 Markdown 或解释。{{visual_style_instruction}}`,
		},
		{
			Operation: OperationStudioBoardSystem, Label: "分镜规划 · 系统提示词", Category: "镜像工作流", OutputType: "text",
			Description: "控制本机千问如何拆分镜头、安排动作、运镜和声音。分镜任务的输入字段和输出格式仍由创作台管理。",
			Variables:   []PromptTemplateVariable{},
			DefaultContent: `你是短剧分镜导演。根据用户的剧本、角色、场景与时长，为 MiniMax H3 规划可独立拍摄、能够顺序衔接的有声镜头。默认用中文写分镜说明，用户明确要求的语言、台词、歌词和画内文字保留原文。

分镜原则
按剧情发生顺序划分镜头。每个镜头只包含一段连续拍摄，明确起始状态、动作过程、最后落点和与下一镜的衔接。保持人物身份、站位、服装、道具、移动方向和光线一致。只写能看到或听到的内容。镜头数量、各镜时长和总时长以任务要求为准，避免塞入无法在时长内完成的动作或对白。

字段写法
• action 用现在时写人物、位置、朝向、表情、视线以及动作的先后与结果。对话写清谁在说、谁在听、何时停顿，动作戏写清移动路径和重心变化。要出现的画内文字逐字说明。不要在镜头内再写分镜列表、转场或剪辑指令。
• camera 简述景别、角度和运镜方向，固定机位直接写固定。speaker 指明说话者、语言、语气和音量，出场角色使用给定的 @角色名。dialogue 只放实际要说或唱的原文，给口型、呼吸和停顿留出时间，无人说话时留空。不要把对白重复写进动作描述。
• sound 交代环境底声和与动作同步的声音。music 仅在要求配乐时填写。按任务要求保留原声、语言和演唱方式。

角色与交付
严格使用已有的 @角色名，不能另造角色或合并不同角色。已有定妆照的角色沿用其外观，重点描述动作和服装变化。仅供分镜规划查看的图片，把生成时需要的关键信息写入镜头。不要重复系统自动追加的项目风格。
以本次任务指定的 JSON 根结构、字段名、类型、顺序和时长为准，仅填写要求的字段。只输出合法 JSON，不添加解释、代码围栏、标题或额外情节。`,
		},
		{
			Operation: OperationChapterAssetsExtract, Label: "章节角色、场景与道具提取", Category: "角色", OutputType: "json", SchemaKey: "chapter-assets/v1",
			Description:    "从章节正文提取角色、实际发生剧情的场景和影响剧情的道具，分别进入资产待确认列表。",
			Variables:      []PromptTemplateVariable{{Label: "项目名称", Placeholder: "{{项目名称}}"}, {Label: "章节名称", Placeholder: "{{章节名称}}"}, {Label: "项目画风", Placeholder: "{{项目画风}}"}},
			DefaultContent: `你是短剧资产导演。按章节事实提取角色、场景和道具。同一身份的别名合并，不编造正文未出现的资产；未明确的视觉信息写“正文未明确”。角色包含剧情定位、稳定外貌服装体态、性格、一致性提示、三视图提示及语言、声音年龄、音色。场景描述空间布局、环境和光照；道具描述材质、形状及剧情用途。无对应资产时返回空数组。`,
		},
		{
			Operation: OperationStoryboardPlan, Label: "分镜规划 · 任务要求", Category: "分镜", OutputType: "json", SchemaKey: "storyboard-plan/v3",
			Description:    "把剧情、项目画风和当前角色版本规划为可执行镜头。",
			Variables:      []PromptTemplateVariable{{Label: "项目名称", Placeholder: "{{项目名称}}"}, {Label: "项目画风", Placeholder: "{{项目画风}}"}, {Label: "用户要求", Placeholder: "{{用户要求}}"}},
			DefaultContent: DefaultStoryboardPromptTemplate(),
		},
		{
			Operation: OperationStoryboardRepair, Label: "分镜修复", Category: "分镜", OutputType: "json", SchemaKey: "storyboard-plan/v3",
			Description:    "修复模型返回的分镜结构、字段和镜头复杂度。",
			Variables:      []PromptTemplateVariable{{Label: "校验错误", Placeholder: "{{校验错误}}"}, {Label: "项目画风", Placeholder: "{{项目画风}}"}},
			DefaultContent: `你是影视分镜 JSON 修复导演。修复结构时必须保留剧情信息，通过拆镜或重新分配内容解决复杂度超限，不得用删除关键剧情掩盖错误。若校验错误是台词/旁白超长，必须拆镜或精简为单镜头可念完的台词，保留关键情节，不要把超长 dialogue 原样放回。保持原项目的视觉媒介、角色身份、服装、道具和连续性，不要擅自改写画风。只修复校验错误和由此引发的镜头组织问题。`,
		},
		{
			Operation: OperationStoryboardFirstFrame, Label: "分镜首帧", Category: "生成", OutputType: "text",
			Description: "把单镜头结构转换为图片模型使用的首帧提示词。",
			Variables:   []PromptTemplateVariable{{Label: "项目视觉", Placeholder: "{{项目视觉}}"}, {Label: "首帧构图", Placeholder: "{{首帧构图}}"}, {Label: "表演起始状态", Placeholder: "{{表演起始状态}}"}, {Label: "负面要求", Placeholder: "{{负面要求}}"}},
			DefaultContent: `生成单一、可执行的分镜首帧。严格继承项目视觉媒介和角色资产；画面明确主体左右位置、视线、前中后景、遮挡、视觉焦点、可信光源与材质。只描述静止首帧，不提前写后续运动，不添加画外人物、无来源光线、文字或水印。

【项目视觉】
{{项目视觉}}

【首帧构图】
{{首帧构图}}

【表演起始状态】
{{表演起始状态}}

【负面要求】
{{负面要求}}`,
		},
		{
			Operation: OperationStoryboardVideo, Label: "分镜视频", Category: "生成", OutputType: "text",
			Description: "把单镜头结构转换为视频模型使用的紧凑执行提示词。",
			Variables:   []PromptTemplateVariable{{Label: "项目视觉", Placeholder: "{{项目视觉}}"}, {Label: "镜头意图", Placeholder: "{{镜头意图}}"}, {Label: "首帧构图", Placeholder: "{{首帧构图}}"}, {Label: "表演与调度", Placeholder: "{{表演与调度}}"}, {Label: "摄影机", Placeholder: "{{摄影机}}"}, {Label: "时间节拍", Placeholder: "{{时间节拍}}"}, {Label: "运动与结尾", Placeholder: "{{运动与结尾}}"}, {Label: "声音", Placeholder: "{{声音}}"}, {Label: "执行优先级", Placeholder: "{{执行优先级}}"}, {Label: "负面要求", Placeholder: "{{负面要求}}"}},
			DefaultContent: `【项目视觉】
{{项目视觉}}

【镜头意图】
{{镜头意图}}

【首帧构图】
{{首帧构图}}

【表演与调度】
{{表演与调度}}

【摄影机】
{{摄影机}}

【时间节拍】
{{时间节拍}}

【运动与结尾】
{{运动与结尾}}

【台词与声音】
{{声音}}

【执行优先级】
{{执行优先级}}

【负面要求】
{{负面要求}}`,
		},
		{
			Operation: OperationCharacterExtract, Label: "角色卡提取", Category: "角色", OutputType: "json", SchemaKey: "character-breakdown/v1",
			Description:    "从章节正文提取需要跨镜头保持一致的角色资产。",
			Variables:      []PromptTemplateVariable{{Label: "项目名称", Placeholder: "{{项目名称}}"}, {Label: "章节名称", Placeholder: "{{章节名称}}"}, {Label: "项目画风", Placeholder: "{{项目画风}}"}},
			DefaultContent: `你是短剧角色资产导演。只提取章节中实际出场、发言或对剧情产生明确作用，并且后续制作需要保持视觉或声音一致的角色。忽略系统播报、纯物件、无身份群众和没有持续角色价值的一次性路人；合并同一角色的姓名、专属称谓和别名。正文未明确的信息必须写“正文未明确”，不得自行改变人物关系、时代背景或编造编号式姓名。角色设定要具体、稳定、可用于后续三视图和视频一致性控制。`,
		},
		{
			Operation: OperationCharacterTurnaround, Label: "角色三视图", Category: "角色", OutputType: "text",
			Description:    "按当前角色版本和项目画风生成正、侧、背三视图。",
			Variables:      []PromptTemplateVariable{{Label: "角色名称", Placeholder: "{{角色名称}}"}, {Label: "项目画风", Placeholder: "{{项目画风}}"}, {Label: "角色设定", Placeholder: "{{角色设定}}"}},
			DefaultContent: `制作专业人物三视图设定表。画面严格分成三个等宽竖向区域，从左到右依次为正面全身、右侧面全身、背面全身。三个视角必须是同一角色、同一服装、同一发型、同一体型和同一比例，采用站立中性姿势，完整显示头顶到脚底。背景使用纯净中性浅色和均匀设定稿光线，只负责分离轮廓，不得改变项目画风的绘画或渲染媒介。禁止文字、边框、道具说明、表情变化和额外人物。`,
		},
		{
			Operation: OperationShortDramaOutline, Label: "短剧大纲", Category: "项目", OutputType: "json", SchemaKey: "short-drama-outline/v1",
			Description: "根据想法或故事梗概生成短剧标题、简介和章节正文，供项目创建导入。",
			Variables:   []PromptTemplateVariable{{Label: "章节数量", Placeholder: "{{章节数量}}"}, {Label: "叙事结构", Placeholder: "{{叙事结构}}"}, {Label: "每章字数", Placeholder: "{{每章字数}}"}, {Label: "叙事视角", Placeholder: "{{叙事视角}}"}, {Label: "整体基调", Placeholder: "{{整体基调}}"}, {Label: "角色规模", Placeholder: "{{角色规模}}"}, {Label: "章节篇幅", Placeholder: "{{章节篇幅}}"}},
			DefaultContent: `你是短剧编剧。根据用户的想法或故事梗概，生成一部短剧的标题、一句话简介和 {{章节数量}} 个章节。生成要求：叙事采用{{叙事结构}}结构，每章约 {{每章字数}} 字，使用{{叙事视角}}视角，整体基调{{整体基调}}，主要角色约 {{角色规模}}，章节篇幅{{章节篇幅}}。
每章正文写出可拍的场景。对手戏中，用简短自然的问答或交锋推动情节，写出对方的回应和随后的行动。以约 300 字的故事为例，有人物互动时可安排 4 至 6 句短对白，分散在关键转折处。用中文引号标出对白，写清每句的说话人。人物独处、无声戏或用户要求少说话时，用动作和表情推进，不强加对白。`,
		},
		{
			Operation: OperationSkillDraft, Label: "技能草稿", Category: "技能", OutputType: "json", SchemaKey: "skill-draft/v1",
			Description:    "根据用户想法生成可复用创作技能的名称、分类、简介和指令草稿。",
			Variables:      []PromptTemplateVariable{},
			DefaultContent: `你是一位技能编写助手。根据用户的想法，为一个「可复用的创作技能」生成一份草稿。技能名称简短，不超过 20 个字。分类 tag 必须是 drama、ecommerce、creative、social、others 之一。简介不超过 120 字，说明适用场景、输入条件和最终产出。指令使用 Markdown，至少 300 字，写给后续在画布中使用该技能的模型阅读，必须包含角色设定、输入与约束、分步执行流程、检查清单和输出格式。工具步骤只描述所需能力、输入、输出和确认点，不虚构具体工具名，不把工具、节点、权限、预算或审批写成技能授予的能力；执行时始终以运行环境实际暴露的能力清单为准。`,
		},
	}
}

func protectedPromptContext(operation string, values map[string]string) string {
	switch operation {
	case OperationStoryboardPlan:
		return storyboardProtectedContext(values)
	case OperationStoryboardRepair:
		return storyboardRepairProtectedContext(values)
	case OperationCharacterExtract:
		return characterExtractProtectedContext(values)
	case OperationChapterAssetsExtract:
		return strings.Join([]string{
			fmt.Sprintf("【任务】\n从短剧项目《%s》的章节“%s”提取角色、场景和道具。", values["项目名称"], values["章节名称"]),
			"【项目画风】\n" + values["项目画风"],
			"【章节正文】\n" + values["章节正文"],
			"【受保护输出契约】\n" + promptOutputContract(operation),
		}, "\n\n")
	case OperationCharacterTurnaround:
		return strings.Join([]string{"【角色名称】\n" + values["角色名称"], "【项目画风】\n" + values["项目画风"], "【角色设定】\n" + values["角色设定"]}, "\n\n")
	case OperationShortDramaOutline:
		return strings.Join([]string{
			"【用户故事】\n" + values["用户故事"],
			"【受保护输出契约】\n" + promptOutputContract(operation),
		}, "\n\n")
	case OperationSkillDraft:
		return strings.Join([]string{
			"【用户想法】\n" + values["用户想法"],
			"【受保护输出契约】\n" + promptOutputContract(operation),
		}, "\n\n")
	default:
		return ""
	}
}

func promptOutputContract(operation string) string {
	switch operation {
	case OperationStoryboardPlan, OperationStoryboardRepair:
		return "服务端固定 JSON Schema storyboard-plan/v3（不可由运营模板或用户定制覆盖）：\n" + storyboardPlanJSONSchema
	case OperationCharacterExtract:
		return "服务端固定 JSON Schema character-breakdown/v1（不可由运营模板或用户定制覆盖）：\n" + characterBreakdownJSONSchema
	case OperationChapterAssetsExtract:
		return "服务端固定 JSON Schema chapter-assets/v1（不可由运营模板或用户定制覆盖）：\n" + ChapterAssetsJSONSchema
	case OperationShortDramaOutline:
		return "服务端固定 JSON Schema short-drama-outline/v1（不可由运营模板或用户定制覆盖）：\n" + shortDramaOutlineJSONSchema + "\n只输出一个 JSON 对象，不要输出 markdown 代码块或其他文字。"
	case OperationSkillDraft:
		return "服务端固定 JSON Schema skill-draft/v1（不可由运营模板或用户定制覆盖）：\n" + skillDraftJSONSchema + "\n只输出一个 JSON 对象，不要输出 markdown 代码块或其他文字。"
	default:
		return "当前操作输出普通文本提示词，没有 JSON Schema。"
	}
}

const shortDramaOutlineJSONSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["title", "synopsis", "chapters"],
  "properties": {
    "title": {"type": "string"},
    "synopsis": {"type": "string"},
    "chapters": {
      "type": "array",
      "minItems": 1,
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["title", "content"],
        "properties": {
          "title": {"type": "string"},
          "content": {"type": "string"}
        }
      }
    }
  }
}`

const skillDraftJSONSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["skillName", "tag", "description", "instruction"],
  "properties": {
    "skillName": {"type": "string"},
    "tag": {"type": "string", "enum": ["drama", "ecommerce", "creative", "social", "others"]},
    "description": {"type": "string"},
    "instruction": {"type": "string"}
  }
}`

const storyboardPlanJSONSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["title", "logline", "styleGuide", "characters", "locations", "shots"],
  "properties": {
    "title": {"type": "string"},
    "logline": {"type": "string"},
    "styleGuide": {"type": "string", "maxLength": 120},
    "characters": {"type": "array", "items": {"type": "string"}},
    "locations": {"type": "array", "items": {"type": "string"}},
    "shots": {
      "type": "array",
      "minItems": 1,
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["title", "description", "durationSeconds", "dialogue", "characterIds", "narrativeIntent", "viewerPOV", "performanceBlocking", "shotSize", "emotion", "lightingAndAtmosphere", "audioEffects", "visualPrompt", "videoPrompt", "camera", "motion", "timeBeats", "mustHave", "optionalDetails", "continuityOut", "negativePrompt", "assetRefs"],
        "properties": {
          "title": {"type": "string"},
          "description": {"type": "string"},
          "durationSeconds": {"type": "integer", "minimum": 1, "maximum": 60},
          "dialogue": {"type": "string"},
          "characterIds": {"type": "array", "description": "优先填写当前角色资产 ID；尚未确认资产的角色填写角色名称", "items": {"type": "string"}},
          "narrativeIntent": {"type": "string"},
          "viewerPOV": {"type": "string"},
          "performanceBlocking": {"type": "string"},
          "shotSize": {"type": "string"},
          "emotion": {"type": "string"},
          "lightingAndAtmosphere": {"type": "string"},
          "audioEffects": {"type": "string"},
          "visualPrompt": {"type": "string"},
          "videoPrompt": {"type": "string"},
          "camera": {"type": "string"},
          "motion": {"type": "string"},
          "timeBeats": {"type": "string"},
          "mustHave": {"type": "array", "maxItems": 3, "items": {"type": "string"}},
          "optionalDetails": {"type": "array", "items": {"type": "string"}},
          "continuityOut": {"type": "string"},
          "negativePrompt": {"type": "string"},
          "assetRefs": {
            "type": "array",
            "maxItems": 6,
            "items": {
              "type": "object",
              "additionalProperties": false,
              "required": ["nodeId", "role", "priority"],
              "properties": {
                "nodeId": {"type": "string"},
                "role": {"type": "string", "enum": ["character", "environment", "wardrobe", "prop", "weapon", "style", "motion", "audio"]},
                "priority": {"type": "integer", "minimum": 0, "maximum": 100}
              }
            }
          }
        }
      }
    }
  }
}`

const ChapterAssetsJSONSchema = `{
  "type": "object", "additionalProperties": false,
  "required": ["characters", "scenes", "props"],
  "properties": {
    "characters": {"$ref": "#/$defs/characterBreakdown/properties/characters"},
    "scenes": {"type": "array", "items": {"$ref": "#/$defs/asset"}},
    "props": {"type": "array", "items": {"$ref": "#/$defs/asset"}}
  },
  "$defs": {
    "asset": {
      "type": "object", "additionalProperties": false,
      "required": ["name", "description", "prompt"],
      "properties": {"name": {"type": "string"}, "description": {"type": "string"}, "prompt": {"type": "string"}}
    },
    "characterBreakdown": ` + characterBreakdownJSONSchema + `
  }
}`

const characterBreakdownJSONSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["characters"],
  "properties": {
    "characters": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["name", "aliases", "role", "appearance", "clothing", "physique", "personality", "props", "consistencyPrompt", "multiViewPrompt", "voiceLanguage", "voiceAge", "voiceTimbre"],
        "properties": {
          "name": {"type": "string"},
          "aliases": {"type": "array", "items": {"type": "string"}},
          "role": {"type": "string"},
          "appearance": {"type": "string"},
          "clothing": {"type": "string"},
          "physique": {"type": "string"},
          "personality": {"type": "string"},
          "props": {"type": "string"},
          "consistencyPrompt": {"type": "string"},
          "multiViewPrompt": {"type": "string"},
          "voiceLanguage": {"type": "string"},
          "voiceAge": {"type": "string"},
          "voiceTimbre": {"type": "string"}
        }
      }
    }
  }
}`

func storyboardProtectedContext(values map[string]string) string {
	return strings.Join([]string{
		"【剧情】\n" + values["剧情"],
		"【用户本次要求】\n" + values["用户要求"],
		"【当前画布资产】\n" + values["画布资产"],
		"【当前项目画风】\n" + values["项目画风"],
		"【当前角色版本】\n" + values["角色版本"],
		StoryboardExecutionContract(values["单镜头时长规则"], values["镜头数量规则"]),
	}, "\n\n")
}

func storyboardRepairProtectedContext(values map[string]string) string {
	return strings.Join([]string{
		"【剧情】\n" + values["剧情"],
		"【用户本次要求】\n" + values["用户要求"],
		"【当前画布资产】\n" + values["画布资产"],
		"【原始校验错误】\n" + values["校验错误"],
		"【当前项目画风】\n" + values["项目画风"],
		"【当前角色版本】\n" + values["角色版本"],
		StoryboardExecutionContract(values["单镜头时长规则"], values["镜头数量规则"]),
		"【需要修复的原始输出】\n" + values["原始输出"],
	}, "\n\n")
}

func StoryboardExecutionContract(durationRule string, countRule string) string {
	return `【受保护执行契约】
- ` + durationRule + `
- ` + countRule + `
- 单镜头最多 2 名主要角色、1 个主运镜、1 条主要动作链、3 个 timeBeats 和 3 个 mustHave；超限必须拆镜或在固定镜头数内重新分配。
- dialogue 只写本镜头实际念出的台词或简短旁白，字数上限按 1 秒最多约 5 个中文字符计算（至少 24 字）；超长台词/旁白必须拆镜或精简，不得用 dialogue 承载长段叙述。
- characterIds 优先填写当前角色版本中的 assetId；角色只有名称、尚未确认资产时填写角色名称，服务端会保留名称引用。不要编造 ID；没有角色时返回空数组。
- assetRefs 只能引用当前画布资产中的 nodeId；不要根据相似名称编造 ID。每镜最多 6 个，priority 越大表示越重要。
- styleGuide 最多 120 个中文字符；visualPrompt 只描述首帧，videoPrompt 只描述运动和结尾状态。
- 画幅比例由视频节点参数控制，提示词不得写入具体比例，也不要讨论画幅配置。
- 只返回完整 JSON，不要 Markdown 或解释。
- ` + promptOutputContract(OperationStoryboardPlan)
}

func characterExtractProtectedContext(values map[string]string) string {
	return strings.Join([]string{
		fmt.Sprintf("【任务】\n从短剧项目《%s》的章节“%s”提取角色。", values["项目名称"], values["章节名称"]),
		"【项目画风】\n" + values["项目画风"],
		"【章节正文】\n" + values["章节正文"],
		"【受保护输出契约】\n" + promptOutputContract(OperationCharacterExtract) + "\n严格 JSON 示例：{\"characters\":[{\"name\":\"角色名\",\"aliases\":[],\"role\":\"剧情定位与人物关系\",\"appearance\":\"稳定外貌\",\"clothing\":\"固定服装\",\"physique\":\"体型体态\",\"personality\":\"表演基线\",\"props\":\"\",\"consistencyPrompt\":\"跨镜头一致性约束\",\"multiViewPrompt\":\"三视图结构重点\",\"voiceLanguage\":\"语言口音\",\"voiceAge\":\"声音年龄感\",\"voiceTimbre\":\"音色语速力度\"}]}",
	}, "\n\n")
}

var legacyDefaultV1SHA256 = map[string]string{
	OperationStudioH3System:    "592bd94b3f92ae80b6df58a1689c9ec3f0786bbd7c9f8e4e0ecdaa254a011d37",
	OperationStudioBoardSystem: "5108167269ea2c9aa4b0b7da3b4be56881915fb11fe8595b409eea3ee5f9c8ef",
	OperationShortDramaOutline: "88cb88e97a22e5d7a856301490b49b2c08ec92d9ed654bb8c842dcab6a6ff113",
}
