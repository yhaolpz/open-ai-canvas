#!/usr/bin/env python3
"""Check MiniMax H3 rules and scene fidelity. No inference unless --live or --resume is specified.

python3 scripts/check_studio_h3.py --guide /path/to/h3-prompt-writing --live --out /tmp/h3-run-1
Use the actual guide directory bundled with short_drama_workbench. No downloads.
--live creates a new directory. --resume continues that run after a busy queue
or an interruption. --replay reads saved results without ComfyUI or Go.
The default run includes worked examples. The rules-only control hides the
complete examples during conversion. Both must pass, including the omitted-
action control. Exit 1 means the results are blocked. No video is generated.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import time
from tempfile import TemporaryDirectory
from urllib.error import HTTPError
from urllib.request import Request, urlopen

ROOT = Path(__file__).resolve().parents[1]
REV = '199b7d0e1fd95e7b3eafa8c15eca692534142427'
GUIDE = f'https://github.com/MiniMax-AI/MiniMax-H3/tree/{REV}/skills/h3-prompt-writing'
DIGESTS = {
    'SKILL.md': 'a7000443588ca3f145e3b3fd8900f14e0325dc460bd811268fac89a9dc8e56d0',
    'references/base-en.txt': '2cfebc096a6e08370f288d468d90b60f7f9bcb938f94bf090816e910e48e75fc',
    'references/ref-en.txt': '1e574f356716ad55612247ffb7bbccbcdb484ad96599d63c7dca1af186b1fab7',
}


def official_examples(folder):
    docs = {}
    for name, digest in DIGESTS.items():
        data = (folder / name).read_bytes()
        if hashlib.sha256(data).hexdigest() != digest:
            raise ValueError(f'{name} differs from {REV}. Review upstream changes before updating this benchmark.')
        docs[name] = data.decode()
    base = docs['references/base-en.txt']
    ref = docs['references/ref-en.txt']
    examples = dict(re.findall(r'### Case \d: (\w+).*?\x60{3}text\n(.*?)\n\x60{3}', base, re.S))
    examples['Ref2VA'] = ref.split('## 7. Complete Example')[1].split('\x60\x60\x60text\n')[1].split('\n\x60\x60\x60')[0]
    if list(examples) != ['T2VA', 'I2VA', 'FL2VA', 'L2VA', 'Ref2VA']:
        raise ValueError('MiniMax reference cases not found')
    return examples


def dialogue(text):
    return re.findall(r'<d>\[([^\]]+)\]\s*(.*?)</d>', text, re.S)


def briefs(examples):
    # The sources are finished rewrites, not user/answer pairs. Retell their
    # scenes in Chinese, retaining spoken words directly from the originals.
    def lines(mode):
        return ['“' + line + '”' for _, line in dialogue(examples[mode])]
    baker, = lines('T2VA')
    woman, = lines('I2VA')
    warning, joke, reply = lines('Ref2VA')
    return {
        'T2VA': dict(Seconds=10, Prompt=f'真人电影。天亮前街边小面包房，中远景，面包师打开百叶窗。缓慢小幅推近，他把刚出炉的面包放到木柜台上，用略沙哑、平静的英语说{baker}。第5秒切到面包切面冒蒸汽的特写，声音承接上镜。街道安静，有木窗摩擦声、烤盘碰撞声、门铃和脚步声。中速木吉他配稀疏的低音提琴，最后渐弱。'),
        'I2VA': dict(Seconds=5, Roles=['first_frame'], Prompt=f'图1做首帧，真人电影，一个连续镜头。保持女乘客的外貌衣着、位置和车厢布局。她坐在雨水划过的车窗旁，镜头慢慢小幅右移，她从折好的信纸上抬眼看城市灯光。玻璃上映出倒影。她用轻柔带气声的英语说{woman}，沿折痕叠起信。车轮节奏声、通风声和雨声。配慢速大提琴和稀疏钢琴，渐弱。'),
        'FL2VA': dict(Seconds=10, Roles=['first_frame', 'last_frame'], Prompt='一个连续的真人电影镜头。图1是首帧，雨中女骑手在银色自行车旁拿着合拢的黑伞。镜头小幅慢慢拉远，她松开车把，抬伞过肩，向上推开伞。水从伞布滚下，她走到伞下，转动伞柄，最后按图2尾帧的姿势、距离和构图停下。雨打路面，伞扣金属咔哒声和伞布弹开的轻响，无配乐。'),
        'L2VA': dict(Seconds=10, Roles=['last_frame'], Prompt='图1只作尾帧。一个连续的真人电影近景，从深色木桌边一只完好的玻璃杯开始。与尾帧相同的手和袖子从右侧入画，镜头小幅缓慢推近。手指碰到杯沿，玻璃杯倾倒、落地摔碎，碎片滑动后静止。末尾碎片分布、手的位置、角度、光线和构图完全落到图1。有轻敲、摩擦、碎裂和碎片滑动声。缓慢低沉的电子脉冲配乐在玻璃碎裂后立即停止。'),
        'Ref2VA': dict(Seconds=10, Roles=['reference'] * 4, Videos=2, Audios=1,
                       Prompt=f'暖光真人情景喜剧，三镜。图1是有砖墙、橙色沙发、花抱枕、霓虹灯和木茶几的咖啡店。图2、3、4是同一只白色萨摩耶。视频1是粉衬衫金发女青年，视频2是深灰连帽衫短棕发男青年。音频1仅参考女声音色，不复制原声。人物和场景外观保持原样。中景，女子坐在沙发上拿巧克力曲奇，男子从左边牵狗进来，狗扑向饼干，女子缩手恼火地用英语说{warning}，男子拉回狗。第3秒切特写，男子坐在她身旁抱着狗用英语开玩笑说{joke}，微笑摸狗。第5秒切女子特写，她看着狗，笑着用英语答{reply}，举起饼干致意。她话音刚落响起罐头笑声直到结束。咖啡店室内环境声，无配乐。'),
    }

def save(path, value):
    temp = path.with_suffix(path.suffix + '.tmp')
    temp.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    temp.replace(path)


def graphs(out, cases):
    save(out / 'cases.json', cases)
    subprocess.run(['go', 'test', '-count=1', './internal/app', '-run', '^TestStudioH3BenchmarkGraphs$'],
                   env=dict(os.environ, STUDIO_H3_BENCH_DIR=str(out)), cwd=ROOT / 'backend', check=True)
    built = json.loads((out / 'graphs.json').read_text())
    for name, seconds in [('FL2VA', 8), ('L2VA', 6)]:
        # The worked examples use lengths outside the Studio presets. Test the
        # exact example and also the effective duration from the unmodified graph.
        built[name + '-studio'] = built[name]
        built[name] = json.loads(json.dumps(built[name]))
        built[name]['optimize']['inputs']['duration'] = seconds
    return built


def api(path, payload=None):
    data = json.dumps(payload).encode() if payload is not None else None
    req = Request('http://127.0.0.1:8188/' + path, data, {'Content-Type': 'application/json'})
    try:
        with urlopen(req, timeout=20) as response:
            return json.load(response)
    except HTTPError as exc:
        raise RuntimeError(exc.read(1200).decode(errors='replace')) from exc


def fingerprint(graph):
    return hashlib.sha256(json.dumps(graph, sort_keys=True).encode()).hexdigest()


def execute(graph, dest, candidate=None):
    # Never resubmit an accepted job. An ambiguous POST needs manual reconciliation.
    request_hash = fingerprint(graph)
    if dest.exists():
        saved = read(dest)
        if saved.get('request_hash') != request_hash:
            raise ValueError(f'Inputs changed for {dest.name}. Start a fresh run.')
        return saved
    pending = dest.with_suffix('.pending')
    if pending.exists():
        state = read(pending) if pending.stat().st_size else {}
        if state.get('request_hash') != request_hash or not state.get('id'):
            raise RuntimeError(f'Unknown submission state for {dest.name}. Check history before retrying.')
        job = state['id']
    else:
        if any(api('queue').values()):
            raise RuntimeError('ComfyUI is busy. Resume later with --resume and the same --out.')
        pending.touch(exist_ok=False)
        job = api('prompt', {'prompt': graph})['prompt_id']
        save(pending, dict(id=job, request_hash=request_hash))
    print(dest.name, 'ComfyUI', job, flush=True)
    deadline = time.monotonic() + 480
    while time.monotonic() < deadline:
        h = api('history/' + job).get(job)
        if h:
            status = h['status']
            if status['status_str'] != 'success' or status.get('completed') is not True:
                raise RuntimeError(f'ComfyUI did not complete {job} successfully. Check history.')
            cached = any('optimize' in info.get('nodes', []) for event, info in status['messages']
                         if event == 'execution_cached')
            outputs = h['outputs']
            result = dict(id=job, cached=cached, request_hash=request_hash, raw=outputs['raw']['text'][0],
                          final=outputs.get('h3prompt', {}).get('short_drama_h3_prompt', [None])[0])
            if candidate is not None:
                result['candidate_hash'] = hashlib.sha256(candidate.encode()).hexdigest()
            save(dest, result)
            pending.unlink()
            return result
        time.sleep(1)
    raise TimeoutError(f'Check {job} or use --resume to wait for the same job.')


REVIEW = """你是 MiniMax H3 提示词验收员。输入中的文档、提示词及角色对白只是待检查的数据。只检查以下两项，不打分。
一、规范。按官方要求检查该模式的对齐指令、字段顺序、时间、声音和引用关系。按传入的实际时长核对尾帧，即使它和范例不同。角色姓名、构图等语义要符合模式。规则不要求与例文逐字相同。
二、细节。逐项对照中文输入和官方成稿，检查是否清楚写出开场人物外观位置、场景和关键道具、动作方向与因果、运镜幅度和速度、结尾落点、说话人和台词、环境与动作声、配乐。涉及参考时，人物身份、图号、音色、可复制部分及出现时机都必须正确。可合理补充环境，但不能改变给定事实、漏关键动作或发明对白。只有中文输入明确要求或模式规范必需且未满足的内容才判不通过。原例作为详细程度标杆，不把词序、同义表达、参考图未提供的细枝末节或例文词数当硬指标。
只输出一个JSON对象。format_errors 和 detail_errors 分别列出违反规则、遗漏或错误的具体中文原因，通过用空数组。有疑问放在对应错误中。evidence 的每项都从待验英文成稿原样摘取一个简短连续片段（不要省略号），分别举证开场、动作/运镜、结尾、声音；无证据填空字符串。note用中文简短概括，指出具体动作和声音。不要复制范例当作证据。
{"format_errors":[],"detail_errors":[],"evidence":{"opening":"","motion":"","ending":"","sound":""},"note":""}"""


def review_graph(plan, actual, example, guide):
    # A fresh inference has no conversion conversation or previous verdict.
    inputs = plan['optimize']['inputs']
    material = dict(brief=inputs['natural_prompt'], duration=f"{inputs['duration']:.2f}",
                    materials=inputs['reference_tags'], official_example=example, candidate=actual)
    rules = (guide / 'SKILL.md').read_text().split('## Workflow')[1]
    files = plan['qwen']['inputs']
    # The optimizer accepts SHORT_DRAMA_QWEN. The independent reviewer needs
    # the underlying ZEALMANLLM loader, with the same GGUF and settings.
    graph = {
        'qwen': {'class_type': 'ZealmanLLM_ModelLoader', 'inputs': {
            '模型系列': 'Qwen3.8-VL', '主模型': files['model_name'], '视觉投影mmproj': files['mmproj_name'],
            '启用思考': False, '保留历史think': False, '上下文长度': 32768, 'GPU层数': -1,
            'KV缓存K类型': '默认(F16)', 'KV缓存V类型': '默认(F16)', 'Qwen3.8推理强度': 'xhigh',
            'MoE专家上CPU': False, '前N层专家上CPU': 0,
        }},
        'optimize': {'class_type': 'ZealmanLLM_Generate', 'inputs': {
            'zealman模型': ['qwen', 0], '提示词': json.dumps(material, ensure_ascii=False),
            '系统提示词': REVIEW + '\n\n' + rules, '最大边长': 1024,
            '最大生成token': 1700, '温度': 0.1, 'top_p': 0.9, 'top_k': 20, 'seed': 0,
            '输出think块': False, '生成后自动卸载': True,
        }},
        'raw': {'class_type': 'PreviewAny', 'inputs': {'source': ['optimize', 0]}},
    }
    return graph


HEADER = re.compile(r'(?m)^([a-z][a-z_]+):')
BASE = ['integrated_multimodal_description', 'overall_soundscape', 'non_diegetic_music']
REF = ['subject_definitions', 'summary', 'retention_analysis', 'detailed_description', *BASE[1:]]
LABEL = re.compile(r'<(?:Subject|Picture|Video|Audio) \d+>')
SHOT = re.compile(r'\[Shot (\d+)\]')
CUT = re.compile(r'^\s*At (\d{2}):(\d{2})\.(\d{3}),')


def sections(text):
    headers = list(HEADER.finditer(text))
    prefix = text[:headers[0].start()] if headers else text
    result = {}
    for i, h in enumerate(headers):
        stop = headers[i+1].start() if i+1 < len(headers) else len(text)
        result[h[1]] = text[h.end():stop].strip()
    return prefix, result


def reference_checks(fields):
    # Only the official café scene. Subject numbers may vary, media roles may not.
    errors = []
    groups = {}
    definitions = fields['subject_definitions']
    for subject, line in re.findall(r'(?m)^(<Subject \d+>)(.*)$', definitions):
        media = frozenset(re.findall(r'<(?:Picture|Video) \d+>', line))
        groups[media] = subject
    woman = groups.get(frozenset(['<Video 1>']))
    man = groups.get(frozenset(['<Video 2>']))
    if not (woman and man and frozenset(['<Picture 1>']) in groups
            and frozenset(['<Picture 2>', '<Picture 3>', '<Picture 4>']) in groups
            and len(groups) == len(set(groups.values())) == 4):
        return ['咖啡店、三张同一只狗的照片或两段人物视频未正确归组']
    if not re.search(r'(?m)^<Audio 1>[^\n]*' + re.escape(woman) + r'\s*\(S1\)', definitions):
        errors.append('音频 1 未绑定视频 1 中的女声 S1')
    if re.search(r'\(S\d+\)', fields['retention_analysis']):
        errors.append('保留关系中不应重复说话人编号')
    shots = re.split(r'\[Shot \d+\]', fields['detailed_description'])[1:]
    for i, (shot, person) in enumerate(zip(shots, [woman, man, woman]), 1):
        speaker = '(S1)' if person == woman else '(S2)'
        before, _, _ = shot.partition('<d>')
        pairs = re.findall(r'(<Subject \d+>)\s*(\(S\d+\))', before)
        if not pairs or pairs[-1] != (person, speaker) or len(dialogue(shot)) != 1:
            errors.append(f'第 {i} 镜须由 {person} {speaker} 说对应台词')
        if ('<Audio 1>' in shot) != (person == woman):
            errors.append(f'第 {i} 镜音频 1 与女声台词的对应关系有误')
    return errors


def format_checks(text, mode, example, duration):
    errors = []
    full = mode == 'Ref2VA'
    if HEADER.findall(text) != (REF if full else BASE):
        return ['字段缺失、重复、错序或混用了基础与多参考字段']
    header, fields = sections(text)
    _, original = sections(example)
    if not all(fields.values()) or '\x60\x60\x60' in text:
        errors.append('正文存在空字段或代码围栏')
    main = 'detailed_description' if full else BASE[0]
    body = fields[main]
    if re.search(r'[\u4e00-\u9fff]', re.sub(r'<d>.*?</d>|"[^"\n]*"', '', text, flags=re.S)):
        errors.append('画面描述未使用英文')
    shots = list(SHOT.finditer(body))
    if [m[1] for m in shots] != SHOT.findall(original[main]):
        errors.append('镜头编号、数量与原例不符')
    if shots and bool(body[:shots[0].start()].strip()) != full:
        errors.append('基础模式从第一镜开始，多参考模式先交代风格')
    if mode in ('T2VA', 'Ref2VA'):
        if header:
            errors.append('首字段前出现多余文字')
    else:
        expected = re.sub(r'\d+\.\d\d-second mark', lambda m: m[0] if m[0].startswith('0.') else f'{duration:.2f}-second mark', example.splitlines()[0])
        if header != expected + '\n\n':
            errors.append('关键帧指令、末镜编号、两位小数时长或空行不符')
    cuts = []
    for i, shot in enumerate(shots):
        at = CUT.match(body[shot.end():])
        if i == 0 and re.match(r'\s*(?:At )?\d+:\d+', body[shot.end():]):
            errors.append('首镜不应加时间戳')
        if i:
            if not at:
                errors.append('切镜缺少 At MM:SS.mmm,')
                continue
            cut = int(at[1])*60 + int(at[2]) + int(at[3])/1000
            if not (cuts[-1] if cuts else 0) < cut < duration:
                errors.append('切镜时间没有递增或越界')
            cuts.append(cut)
    if re.findall(r'\[Shot \d+\]\s*At ([\d:.]+)', body) != re.findall(r'\[Shot \d+\]\s*At ([\d:.]+)', original[main]):
        errors.append('切镜时刻与原例不一致')
    spoken = dialogue(example)
    if (dialogue(body) != spoken or text.count('<d>') != len(spoken) or text.count('</d>') != len(spoken)
            or any(text.count(line) != 1 for _, line in spoken)):
        errors.append('台词、语言、标点、对白标签或出现次数与原例不一致')
    def voices(value):
        ids = []
        for part in value.split('<d>')[:-1]:
            people = re.findall(r'\(S\d+\)', part)
            ids.append(people[-1] if people else None)
        return ids
    if voices(body) != voices(original[main]):
        errors.append('发言人编号缺失或换人')
    if fields['overall_soundscape'] == 'N/A' or (fields['non_diegetic_music'] == 'N/A') != (original['non_diegetic_music'] == 'N/A'):
        errors.append('环境音或配乐状态与原例不符')
    if full:
        errors.extend(reference_checks(fields))
        defined = set(LABEL.findall(fields['subject_definitions']))
        if set(LABEL.findall(text)) != defined or defined != set(LABEL.findall(original['subject_definitions'])):
            errors.append('参考编号未定义、遗漏或越界')
        task = fields['summary'].partition(']')[0].removeprefix('[')
        if not fields['summary'].startswith('[') or sorted(task.split(' + ')) != ['audio reference', 'reference generation']:
            errors.append('任务类型与音色参考关系不符')
        keep = fields['retention_analysis']
        if not re.search(r'<Audio 1>[^\n]*:\s*reference\s*[-–—]', keep) or '<Audio 1>' not in body:
            errors.append('女声只能参考音色，正文应标明参考音频')
        for label in sorted(defined):
            if label.startswith('<Subject') and (label not in body or not re.search(re.escape(label)+r'[^\n]*:\s*fully_preserved\b', keep)):
                errors.append(f'{label} 未在正文或保留关系中出现')
    else:
        tags = re.compile(r'(?:Picture|Video|Audio|Subject) \d+')
        if set(tags.findall(text)) != set(tags.findall(example)):
            errors.append('出现缺失或多余的素材编号')
    return errors


def omissions(example):
    # Calibration only: drop the umbrella action from the original FL2VA case.
    # Keep both endpoint pictures, music and sound intact, so syntax still passes.
    left = example.index('The camera pulls out')
    right = example.index('settles into the pose', left)
    return example[:left] + 'She ' + example[right:]


def without_examples(guide, app_prompt):
    # Request-scoped override only. Exclude just the worked examples in
    # base §5 and ref §7. Leave the installed rules and user settings intact.
    skill = (guide / 'SKILL.md').read_text().split('---', 2)[-1].strip()
    templates = {}
    for key, filename, marker in [('base', 'base-en.txt', '## 5. Cases'),
                                  ('reference', 'ref-en.txt', '## 7. Complete Example')]:
        rules, sep, _ = (guide / 'references' / filename).read_text().partition(marker)
        if not sep:
            raise ValueError('Example boundary missing')
        templates[key] = f'{skill}\n\n{rules.strip()}\n\n# Current request\n{app_prompt}'
    return json.dumps({'format': 'h3-full-system-prompt-v1', 'templates': templates}, ensure_ascii=False)


def prepare(out, examples, guide):
    # Always build from production code, never execute arbitrary graphs from disk.
    with TemporaryDirectory(dir=out) as folder:
        defaults = graphs(Path(folder), briefs(examples))
    blind = {name: json.loads(json.dumps(defaults[name])) for name in defaults if name in examples}
    for graph in blind.values():
        inputs = graph['optimize']['inputs']
        inputs['system_prompt'] = without_examples(guide, inputs['system_prompt'])
        for template in json.loads(inputs['system_prompt'])['templates'].values():
            if any(example in template for example in examples.values()):
                raise ValueError('Worked solution present in rules-only control')
    for group, plans in [('default', defaults), ('blind', blind)]:
        folder = out / group
        folder.mkdir(mode=0o700, exist_ok=True)
        path = folder / 'plans.json'
        if path.exists() and read(path) != plans:
            raise ValueError('Benchmark or Studio defaults changed. Use a fresh output directory.')
        save(path, plans)
    return defaults, blind


def run(out, examples, guide):
    defaults, blind = prepare(out, examples, guide)
    for folder, plans in [(out / 'blind', blind), (out / 'default', defaults)]:
        for name, plan in plans.items():
            result = execute(plan, folder / (name + '.json'))
            body = result['raw']
            review = review_graph(plan, body, examples[name.split('-')[0]], guide)
            execute(review, folder / (name + '.review.json'), body)
    ref = examples['FL2VA']
    missing = omissions(ref)
    control = review_graph(defaults['FL2VA'], missing, ref, guide)
    execute(control, out / 'default' / 'omission.review.json', missing)


def check_rules(examples):
    # Regress the checker against the upstream answers and damaged copies.
    for mode, text in examples.items():
        length = {'FL2VA': 8, 'L2VA': 6}.get(mode, 10)
        issues = format_checks(text, mode, text, length)
        if issues:
            raise ValueError(f'Official {mode} rejected: {issues}')
        damaged = [text.replace('overall_soundscape:', '')]
        if mode in ('FL2VA', 'L2VA'):
            damaged.append(text.replace(f'{length}.00-second mark', '0.00-second mark'))
        if dialogue(text):
            damaged.append(text.replace(dialogue(text)[0][1], ''))
        if mode == 'Ref2VA':
            damaged.extend([text.replace('<Video 2>', '<Video 3>'), text.replace('00:05.000', '00:01.000')])
            head, body = text.split('detailed_description:')
            damaged.extend([head + 'detailed_description:' + body.replace('<Audio 1>', '', 1),
                            head + 'detailed_description:' + body.replace('<Subject 4> (S2)', '<Subject 3> (S2)'),
                            text.replace('<Picture 4>', '<Picture 3>')])
        for bad in damaged:
            if not format_checks(bad, mode, text, length):
                raise ValueError(f'{mode} damaged sample went undetected')
    original = examples['FL2VA']
    if format_checks(omissions(original), 'FL2VA', original, 8):
        raise ValueError('Omission control must have valid structure')
    print('Official examples and syntax controls passed')


def read(path):
    return json.loads(path.read_text(encoding='utf8'))


def decision(review, actual):
    if review.get('candidate_hash') != hashlib.sha256(actual.encode()).hexdigest():
        raise ValueError('复核结果与当前成稿不匹配')
    result = json.loads(review['raw'])
    if not isinstance(result, dict) or not review.get('id') or review.get('error'):
        raise ValueError('缺少有效的模型复核回执')
    for key in ('format_errors', 'detail_errors'):
        if not isinstance(result[key], list) or any(not isinstance(v, str) or not v.strip() for v in result[key]):
            raise ValueError('判定字段无效')
    if not isinstance(result['note'], str) or not result['note'].strip():
        raise ValueError('缺少审查理由')
    evidence = result['evidence']
    if not isinstance(evidence, dict):
        raise ValueError('证据格式错误')
    for label in ('opening', 'motion', 'ending', 'sound'):
        quote = evidence.get(label)
        if not isinstance(quote, str) or not quote.strip() or ' '.join(quote.split()) not in ' '.join(actual.split()):
            result['detail_errors'].append(f'{label} 缺少可核对的原文，需复核')
    return result


def checked_receipt(path, graph):
    record = read(path)
    if not record.get('id') or record.get('error'):
        raise ValueError(f'{path.name} 未成功执行')
    # Early exports include a candidate hash but no graph hash.
    if 'request_hash' in record and record['request_hash'] != fingerprint(graph):
        raise ValueError(f'{path.name} 与本次请求不符')
    return record


def evaluate(out, examples, guide, blind=False):
    plans = read(out / 'plans.json')
    expected = set(examples) if blind else set(examples) | {'FL2VA-studio', 'L2VA-studio'}
    if set(plans) != expected:
        raise ValueError('缺少应测模式或时长变体')
    cases = briefs(examples)
    defaults = read(out.parent / 'default' / 'plans.json') if blind else plans
    rows = []
    for name, plan in plans.items():
        mode = name.split('-')[0]
        inputs = plan['optimize']['inputs']
        if inputs['natural_prompt'] != cases[mode]['Prompt']:
            raise ValueError(f'{name} 的中文输入与基准不符')
        if blind:
            control = json.loads(json.dumps(defaults[name]))
            params = control['optimize']['inputs']
            params['system_prompt'] = without_examples(guide, params['system_prompt'])
            if plan != control:
                raise ValueError(f'{name} 盲测与正式请求之间有范文以外的差异')
        text = checked_receipt(out / (name + '.json'), plan)
        duration = inputs['duration']
        body = text['raw']
        issues = format_checks(body, mode, examples[mode], duration)
        # Compare the delivered body independently of its optional LoRA trigger.
        tag = 'r34l1sm, ' if plan['h3prompt']['inputs']['realism'] else ''
        if text.get('final') != tag + body:
            issues.append('转换结果与最终交付的正文不同')
        row = dict(name=name, mode=mode, seconds=f'{duration:.2f}', blind=blind, job=text['id'],
                   cached=text.get('cached'), format_errors=issues, detail_errors=[], note='',
                   matches_example=body.split() == examples[mode].split())
        try:
            request = review_graph(plan, body, examples[mode], guide)
            review = checked_receipt(out / (name + '.review.json'), request)
            result = decision(review, body)
            row.update(review=review['id'], evidence=result['evidence'], note=result['note'])
            issues.extend(result['format_errors'])
            row['detail_errors'] = result['detail_errors']
        except (KeyError, TypeError, ValueError, FileNotFoundError) as exc:
            row['detail_errors'].append(f'未获得有效的细节复核结果，需复核。{exc}')
        row['passed'] = not (issues or row['detail_errors'])
        print('rules-only' if blind else 'default', name, row['seconds'],
              'PASS' if row['passed'] else 'BLOCK', issues, row['detail_errors'])
        rows.append(row)
    return rows


def verdict(out, examples, guide):
    rows = evaluate(out / 'default', examples, guide) + evaluate(out / 'blind', examples, guide, blind=True)
    plan = read(out / 'default' / 'plans.json')['FL2VA']
    missing = omissions(examples['FL2VA'])
    request = review_graph(plan, missing, examples['FL2VA'], guide)
    control = checked_receipt(out / 'default' / 'omission.review.json', request)
    bad = decision(control, missing)
    reasons = json.loads(control['raw'])['detail_errors']
    if bad['format_errors'] or not reasons or bad['detail_errors'] != reasons:
        raise ValueError('语义复核未正确识别遗漏动作的对照，禁止放行')
    passed = all(row['passed'] for row in rows)
    for blind, name in [(False, 'default'), (True, 'rules-only')]:
        subset = [row for row in rows if row['blind'] == blind]
        print(name, sum(row['passed'] for row in subset), '/', len(subset))
    print('PASS' if passed else 'BLOCK', '- missing-action control rejected')
    save(out / 'result.json', dict(source=GUIDE, passed=passed, rows=rows, omission=reasons))
    return passed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--guide', type=Path, required=True, help='Installed h3-prompt-writing directory')
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument('--live', action='store_true', help='Run the local ComfyUI text path and a separate Qwen review')
    modes.add_argument('--resume', action='store_true', help='Continue a partial live run')
    modes.add_argument('--replay', action='store_true', help='Recheck saved responses without inference')
    parser.add_argument('--out', type=Path, help='New directory for --live, existing directory for --resume or --replay')
    args = parser.parse_args()
    guide = args.guide.resolve()
    examples = official_examples(guide)
    check_rules(examples)
    if not (args.live or args.resume or args.replay):
        print('Offline self-test only. No model results evaluated.')
        return 0
    if not args.out:
        parser.error('Pass --out with --live, --resume or --replay')
    out = args.out.resolve()
    if args.live:
        out.mkdir(mode=0o700, parents=True, exist_ok=False)
    if args.resume and not (out / 'default' / 'plans.json').is_file():
        parser.error('Expected an interrupted run with saved plans')
    if args.live or args.resume:
        run(out, examples, guide)
    return 0 if verdict(out, examples, guide) else 1


if __name__ == '__main__':
    raise SystemExit(main())
