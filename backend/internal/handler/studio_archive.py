"""Portable archives for the single-owner SQLite edition. No SQL or paths from a ZIP are executed."""
import base64, gzip, hashlib, json, os, re, shutil, sqlite3, stat, sys, tempfile, zipfile
from pathlib import Path, PurePosixPath
from collections import defaultdict
from datetime import datetime, timezone

FORMAT = 'ahab-studio/1'
GROUPS = {
    'drama': 'projects project_units drama_productions drama_settings_presets drama_casts drama_episodes drama_shots drama_segments drama_takes drama_jobs shot_asset_references production_task_links project_asset_folders project_asset_links project_asset_candidates style_profiles',
    'canvas': 'canvas_projects canvas_snapshots canvas_snapshot_resources canvas_unit_links',
    'assets': 'assets asset_folders asset_versions asset_representations character_voice_bindings voice_profiles',
    'conversations': 'creation_runs creation_conversations creation_conversation_messages creation_conversation_resources cloud_agent_executions cloud_agent_pi_sessions cloud_agent_history_archives cloud_agent_message_records cloud_agent_event_records cloud_agent_canvas_mutations',
    'history': 'tasks task_resource_references',
    'skills': 'skills skill_versions skill_files skill_library_categories user_skill_states',
    'prompts': 'user_prompt_customizations',
    'memory': 'agent_memory_documents agent_memory_document_revisions agent_memory_settings agent_memory_revisions agent_memory_proposals agent_profiles agent_lessons',
}
TABLES = ['resource_objects','resources'] + [t for names in GROUPS.values() for t in names.split()]
PARENTS = {t: ('project_id','projects') for t in ('project_units drama_casts drama_episodes drama_shots drama_segments drama_takes drama_jobs project_asset_folders project_asset_links project_asset_candidates canvas_unit_links').split()}
PARENTS.update(asset_versions=('asset_id','assets'),asset_representations=('asset_version_id','asset_versions'),character_voice_bindings=('asset_version_id','asset_versions'),canvas_snapshot_resources=('snapshot_id','canvas_snapshots'),task_resource_references=('task_id','tasks'),skill_versions=('skill_id','skills'),skill_files=('skill_version_id','skill_versions'))
PARENTS.update(shot_asset_references=('shot_id','drama_shots'), production_task_links=('task_id','tasks'))
OWNERS = dict(skills='owner_id',skill_library_categories='owner_id',agent_lessons='author_user_id')
FINAL = {'succeeded','completed','failed','canceled','cancelled','stopped','text_replay','interrupted','aborted','done','expired','superseded'}
SECRET = re.compile(r'^(?:api[_-]?(?:key|token)|access[_-]?key|secret[_-]?(?:key|id)|authorization|cookie|password|access[_-]?token|refresh[_-]?token|bearer[_-]?token|session[_-]?token|runningHub(?:Wallet|Upload)ApiKey|privateKey|clientSecret|headers|customHeaders|baseURL|upstreamURL|personalChannels?|userChannels?|credential(?:s)?)$',re.I)
SAFE = re.compile(r'[a-zA-Z0-9_-]{1,96}')
class Invalid(Exception): pass

def check(ok,msg):
    if not ok: raise Invalid(msg)

def encode(x):
    return json.dumps(x,ensure_ascii=False,sort_keys=True,separators=(',',':'),allow_nan=False).encode()

def digest(b): return hashlib.sha256(b).hexdigest()

def scrub(x):
    if isinstance(x,list): return [scrub(v) for v in x]
    if isinstance(x,dict): return {k:scrub(v) for k,v in x.items() if not SECRET.fullmatch(k)}
    if isinstance(x,str) and x.startswith(('enc:v1:', 'enc:v2:')): return ''
    return x

def portable(t,r):
    d=dict(r)
    # Credentials and transient leases must never follow the owner to another instance.
    if t=='tasks':
        for k in ('media_recovery_json','lease_owner','provider_cancel_error','billing_order_id','provider_request_id','execution_diagnostic_json','protocol_binding_json','submission_hash','approval_id'):
            d[k]=''
        for k in ('lease_expires_at','provider_cancel_next_check_at','next_poll_at','creation_submission_id'): d[k]=None
        d.update(agent_execution_ready=int(d.get('operation')=='cloud_agent' and bool(d.get('agent_execution_ready'))),provider_cancel_status='')
    if t=='creation_runs':
        d.update(execution_owner='',lease_expires_at=None)
        if d['status'] not in ('paused', 'completed','cancelled','failed'):d['status']='paused'
    if t=='agent_memory_settings':
        d.update(logical_model_id='',channel_id='',channel_model_key='',model='',compact_started_at=None,compact_task_id='',compact_proposal_id='')
    if t=='cloud_agent_executions': d.update(active_task_id='',media_task_id='',cleanup_pending=0)
    if t=='drama_jobs': d.update(run_while_paused=0,next_retry_at=None)
    if t=='skills': d.update(auto_update=0,sync_error='')
    if t in ('resources','resource_objects'): d.update(public_url='',storage_setting_id='',endpoint='',bucket='')
    for k,v in list(d.items()):
        if isinstance(v,bytes):
            check(t=='cloud_agent_history_archives' and k=='payload_gz_ip','未知二进制记录')
            with gzip.GzipFile(fileobj=__import__('io').BytesIO(v)) as stream: raw=stream.read(64*1024**2+1)
            check(len(raw)<=64*1024**2,'对话归档过大')
            d[k]=base64.b64encode(gzip.compress(encode(scrub(json.loads(raw))),mtime=0)).decode()
        elif isinstance(v,str) and v and (k.endswith('_json') or k=='session_jsonl'):
            def clean(s):
                if not s.strip(): return s
                try: val=json.loads(s)
                except ValueError: raise Invalid('记录内容无法解析 · '+t+'.'+k)
                out=scrub(val)
                return s if val==out else encode(out).decode()
            d[k]='\n'.join(clean(s) for s in v.split('\n')) if k=='session_jsonl' else clean(v)
    return d

def connect(root,write=False):
    db=sqlite3.connect((root/'open_ai_canvas.db').as_uri()+('?mode=rw' if write else '?mode=ro'),uri=True,timeout=10)
    db.row_factory=sqlite3.Row
    db.execute('PRAGMA foreign_keys=ON')
    db.execute('BEGIN IMMEDIATE' if write else 'BEGIN')
    return db

def read_rows(db,owner):
    rows={}
    for t in TABLES:
        if t in PARENTS or t=='resource_objects':continue
        col=OWNERS.get(t,'user_id')
        query='SELECT * FROM '+t+' WHERE '+col+'=?'
        if t=='skills': query+=' AND source_type <> \'builtin\''
        rows[t]=[dict(r) for r in db.execute(query,(owner,))]
    for t,(fk,parent) in PARENTS.items():
        ids={r['id'] for r in rows[parent]}
        rows[t]=[dict(r) for r in db.execute('SELECT * FROM '+t) if r[fk] in ids] if ids else []
    objects={r['object_id'] for r in rows['resources'] if r['object_id']}
    rows['resource_objects']=[dict(r) for r in db.execute('SELECT * FROM resource_objects') if r['id'] in objects] if objects else []
    return rows

def choose(rows,groups):
    check(groups and set(groups)<=GROUPS.keys(),'请选择要迁移的数据')
    roots={t for g in groups for t in GROUPS[g].split()}
    if set(groups)==GROUPS.keys():return rows
    # Follow typed ownership and references in canvas/agent JSON. Do not export
    # the entire media folder for an isolated settings or skills export.
    children=defaultdict(list); targets=defaultdict(list);picked={t:{} for t in TABLES};todo=[]
    for t,items in rows.items():
        for idx,r in enumerate(items):
            ref=(t,idx)
            if t in roots: todo.append(ref)
            ident=r.get('id')
            if ident and len(ident)>=8: targets[ident].append(ref)
            if t in PARENTS: children[r[PARENTS[t][0]]].append(ref)
            if t in ('drama_productions','canvas_projects') and r['project_id']:children[r['project_id']].append(ref)
            if t=='production_task_links' and r['project_id']:children[r['project_id']].append(ref)
            if t=='canvas_snapshots': children[r['canvas_id']].append(ref)
            if t in ('creation_conversation_messages','creation_conversation_resources'):children[r['conversation_id']].append(ref)
            if t.startswith('cloud_agent_') and r.get('run_id'):children[r['run_id']].append(ref)
    while todo:
        t,i=todo.pop()
        if i in picked[t]:continue
        r=rows[t][i];picked[t][i]=r
        if r.get('id'):todo.extend(children[r['id']])
        for k,v in r.items():
            if isinstance(v,str) and (k.endswith('_id') or k.endswith('_json') or k=='session_jsonl'):
                for token in re.findall(r'[A-Za-z0-9_-]{8,}',v):
                    if token in targets:todo.extend(targets[token])
    return {t:[v[i] for i in sorted(v)] for t,v in picked.items()}

def paths(rows,owner):
    keys=set()
    for r in rows['resources']+rows['resource_objects']:
        check(r['provider']=='local' and r['status']=='ready','有未就绪或外部存储的资产，请先保存到本机')
        for field in ('object_key','playback_object_key'):
            key=r.get(field)
            if not key:continue
            check(key.startswith('users/'+owner+'/') and re.fullmatch(r'[a-zA-Z0-9_./-]+',key) and all(x not in ('','.','..') for x in key.split('/')),'媒体路径不合法')
            keys.add('resources/'+key)
        check(r['object_key'],'资产缺少原文件')
        if r['thumbnail_status']=='ready':keys.add('resources/'+r['object_key']+'.thumb-v1.jpg')
    for r in rows['skill_versions']:
        k=r['package_key']
        check(re.fullmatch(r'[A-Za-z0-9_-]+/[A-Za-z0-9_.-]+\.zip',k) and k.split('/')[0]==r['skill_id'],'技能包路径不合法')
        keys.add('skill-packages/'+k)
    return sorted(keys)

def local(root,key):
    p=root/key
    check(p.resolve()==p and root in p.parents,'迁移路径不合法')
    return p

def sha(path):
    h=hashlib.sha256()
    with path.open('rb') as f:
        for part in iter(lambda:f.read(1024*1024),b''):h.update(part)
    return h.hexdigest()

def check_state(rows,owner):
    check(SAFE.fullmatch(owner),'用户标识错误')
    seen={t:{r.get('id') for r in rr} for t,rr in rows.items()}
    for t,rr in rows.items():
        for r in rr:
            if t in PARENTS:
                fk,p=PARENTS[t];check(r[fk] in seen[p],'缺少关联记录 · '+t)
            elif t!='resource_objects':check(r[OWNERS.get(t,'user_id')]==owner,'记录归属不一致 · '+t)
            if t in ('tasks','cloud_agent_executions','drama_jobs'):
                check(r['status'] in FINAL,'请等待任务结束后再迁移 · '+t)
            if t=='drama_productions':check(r['status'] not in ('running','queued','starting'),'请先暂停短剧制作')
            if t=='skills':check(SAFE.fullmatch(r['id']) and r['source_type']!='builtin','不支持替换内置技能')
            if t.startswith('cloud_agent_') and r.get('run_id'):check(r['run_id'] in seen['cloud_agent_executions'],'缺少助手会话')
            for k,v in r.items():
                if v and (k=='resource_id' or k.endswith('_resource_id')) and t!='resource_objects':check(v in seen['resources'],'缺少媒体引用 · '+t+'.'+k)
    for r in rows['shot_asset_references']:
        check(r['asset_version_id'] in seen['asset_versions'],'缺少分镜资产的版本')
    for r in rows['resources']:
        if r['object_id']:check(r['object_id'] in seen['resource_objects'],'缺少媒体对象')
    for r in rows['assets']:
        if r['primary_version_id']:check(r['primary_version_id'] in seen['asset_versions'],'缺少资产版本')
    for r in rows['project_asset_links']:check(r['asset_id'] in seen['assets'],'缺少项目资产')
    for r in rows['skills']:check(r['current_version_id'] in seen['skill_versions'],'缺少技能版本')

def details(rows,files):
    return {'counts':{t:len(v) for t,v in rows.items() if v},'files':len(files),'bytes':sum(f['size'] for f in files.values()),'records':sum(map(len,rows.values()))}

def pack(root,owner,path,groups):
    db=connect(root)
    try: rows=choose(read_rows(db,owner),groups)
    finally:db.close()
    rows={t:[portable(t,r) for r in rr] for t,rr in rows.items()}
    rekey_agent_runs(rows,owner,owner)
    check_state(rows,owner)
    files={};data=encode(rows)
    check(len(data)<=256*1024**2,'记录体积过大，请分批导出')
    with zipfile.ZipFile(path,'w',allowZip64=True) as z:
        z.writestr('records.json',data,compress_type=zipfile.ZIP_DEFLATED)
        for k in paths(rows,owner):
            p=local(root,k);check(p.is_file(),'原文件缺失，无法生成完整备份 · '+k.rsplit('/',1)[-1])
            h=hashlib.sha256();size=0
            with p.open('rb') as f,z.open('files/'+k,'w',force_zip64=True) as dst:
                for chunk in iter(lambda:f.read(1024*1024),b''):
                    dst.write(chunk);h.update(chunk);size+=len(chunk)
            files[k]={'sha256':h.hexdigest(),'size':size}
        check(sum(i['size'] for i in files.values())<30*1024**3,'文件超过 30 GB，请分批导出')
        info={'format':FORMAT,'groups':groups,'owner':owner,'created':datetime.now(timezone.utc).isoformat(),'sha256':digest(data),'files':files}
        z.writestr('manifest.json',encode(info),compress_type=zipfile.ZIP_DEFLATED)
    return dict(details(rows,files),groups=groups)

def run_key(owner,key):
    # Identical to cloudAgentID in the backend. Run IDs are owner scoped.
    return 'ag'+digest((owner+'\x00'+key).encode())[:32]

def rekey_agent_runs(rows,source,owner):
    ids={}
    for r in rows['cloud_agent_executions']:
        state=json.loads(r['state_json']);key=state.get('request',{}).get('idempotencyKey')
        check(isinstance(key,str) and key and run_key(source,key)==r['id'],'助手历史缺少有效执行标识')
        ids[r['id']]=run_key(owner,key)
    check(len(ids)==len(rows['cloud_agent_executions']),'助手执行记录重复')
    if not ids:return
    # The execution and its root task share one ID. Both must be readable after
    # transfer. Readiness means the durable execution exists, not that it is queued.
    linked=set()
    for r in rows['tasks']:
        if r['operation']=='cloud_agent' and r['id'] in ids:
            r['agent_execution_ready']=1;linked.add(r['id'])
    check(linked==set(ids),'缺少助手执行所需的任务记录')
    if source==owner:return
    pat=re.compile(r'ag[0-9a-f]{32}')
    def remap(s):return pat.sub(lambda m:ids.get(m[0],m[0]),s)
    for items in rows.values():
        for r in items:
            for k,v in r.items():
                if k=='payload_gz_ip' and isinstance(v,bytes):
                    # Already bounded and validated when decoding the package.
                    r[k]=gzip.compress(remap(gzip.decompress(v).decode()).encode(),mtime=0)
                elif isinstance(v,str) and (k=='id' or k.endswith(('_id','_json')) or k=='session_jsonl'):r[k]=remap(v)
    for r in rows['cloud_agent_executions']:
        key=json.loads(r['state_json'])['request']['idempotencyKey']
        check(run_key(owner,key)==r['id'],'助手标识存在嵌套依赖，未导入')

def read_package(z,owner,root,stage):
    items=z.infolist();names={i.filename for i in items}
    check(len(items)==len(names) and len(items)<100000,'压缩包包含重复或过多文件')
    check({'manifest.json','records.json'}<=names,'请选择创作台导出的 ZIP')
    check(z.getinfo('manifest.json').file_size<16*1024**2 and z.getinfo('records.json').file_size<=256*1024**2,'记录体积过大')
    check(sum(x.file_size for x in items)<31*1024**3,'压缩包超过容量限制')
    man=json.loads(z.read('manifest.json'));data=z.read('records.json')
    check(man['format']==FORMAT and set(man['groups'])<=GROUPS.keys(),'不支持的备份版本')
    check(man['sha256']==digest(data),'记录校验失败')
    source=man['owner'];rows=json.loads(data);files=man['files']
    check(set(rows)==set(TABLES) and SAFE.fullmatch(owner) and SAFE.fullmatch(source),'备份结构有误')
    check_state(rows,source)
    oldkeys=paths(rows,source)
    check(set(files)==set(oldkeys) and names=={'files/'+k for k in oldkeys}|{'records.json','manifest.json'},'媒体或技能包清单不完整')
    check(shutil.disk_usage(root).free>sum(z.getinfo('files/'+k).file_size for k in oldkeys)+len(data),'磁盘剩余空间不足')
    filemap={}
    for k in oldkeys:
        item=z.getinfo('files/'+k)
        check(stat.S_IFMT(item.external_attr>>16) in (0,stat.S_IFREG) and item.file_size==files[k]['size'],'文件类型或尺寸不匹配')
        dstkey=k.replace('resources/users/'+source+'/', 'resources/users/'+owner+'/',1)
        dest=local(stage,dstkey);dest.parent.mkdir(parents=True,exist_ok=True)
        h=hashlib.sha256()
        with z.open(item) as src,dest.open('xb') as dst:
            for chunk in iter(lambda:src.read(1024*1024),b''):
                dst.write(chunk);h.update(chunk)
        check(h.hexdigest()==files[k]['sha256'],'文件校验失败 · '+k.rsplit('/',1)[-1]);filemap[dstkey]=files[k]
    for t,items in rows.items():
        for i,r in enumerate(items):
            row=portable(t,r)
            for k,v in row.items():
                if k=='payload_gz_ip':
                    check(t=='cloud_agent_history_archives','未知归档')
                    compressed=base64.b64decode(v,validate=True)
                    with gzip.GzipFile(fileobj=__import__('io').BytesIO(compressed)) as stream:raw=stream.read(64*1024**2+1)
                    check(len(raw)<=64*1024**2,'对话归档过大')
                    doc=encode(scrub(json.loads(raw))).decode().replace('users/'+source+'/', 'users/'+owner+'/').replace('"'+source+'"','"'+owner+'"')
                    row[k]=gzip.compress(doc.encode(),mtime=0)
                elif isinstance(v,str):
                    if v==source and k in ('owner_id','user_id','author_user_id','created_by'): row[k]=owner
                    elif k in ('object_key','playback_object_key') or k.endswith('_json') or k=='session_jsonl':
                        row[k]=v.replace('users/'+source+'/', 'users/'+owner+'/').replace('"'+source+'"','"'+owner+'"')
                else:check(v is None or isinstance(v,(int,float)),'字段类型无效')
            items[i]=row
    rekey_agent_runs(rows,source,owner)
    check_state(rows,owner)
    check(set(paths(rows,owner))==set(filemap),'还原路径不匹配')
    for r in rows['resources']:
        info=filemap['resources/'+r['object_key']]
        check(info['size']==r['size'],'原文件大小不一致')
        if r['content_sha256']:check(r['content_sha256']==info['sha256'],'原文件摘要不一致')
    for v in rows['skill_versions']:
        with zipfile.ZipFile(local(stage,'skill-packages/'+v['package_key'])) as pkg:
            infos=pkg.infolist()
            check(len(infos)<20000 and sum(i.file_size for i in infos)<1024**3,'技能包过大')
            check(all(not i.filename.startswith('/') and '..' not in PurePosixPath(i.filename).parts and '\\' not in i.filename and not stat.S_ISLNK(i.external_attr>>16) for i in infos),'技能路径无效')
            check(pkg.testzip() is None,'技能文件校验失败')
    return rows,filemap,man['groups']

def compare_and_apply(db,rows):
    add=skip=0;pending=[]
    for t in TABLES:
        if not rows[t]:continue
        spec=list(db.execute('PRAGMA table_info('+t+')'))
        columns={x['name'] for x in spec};pk=[x['name'] for x in spec if x['pk']];check(pk,'当前版本缺少数据表 · '+t)
        where=' AND '.join(k+'=?' for k in pk);keys=set()
        for r in rows[t]:
            check(columns==r.keys(),'数据结构不兼容 · '+t)
            key=tuple(r[k] for k in pk);check(key not in keys and all(v is not None for v in key),'重复记录 · '+t);keys.add(key)
            prev=db.execute('SELECT * FROM '+t+' WHERE '+where,key).fetchone()
            if prev is not None:
                if portable(t,prev)==portable(t,r):skip+=1;continue
                if t=='agent_memory_documents' and not prev['char_count'] and prev['revision']<=1:
                    if not r['char_count'] and prev['mode']==r['mode']:skip+=1;continue
                    pending.append(('DELETE FROM '+t+' WHERE '+where,key))
                else:raise Invalid('目标已有不同版本，已停止导入，未覆盖原数据 · '+t)
            add+=1
            pending.append(('INSERT INTO '+t+' ('+','.join('"'+k+'"' for k in r)+') VALUES ('+','.join('?' for k in r)+')',tuple(r.values())))
    # Validate uniqueness and foreign keys against a private in-memory snapshot for preview.
    for sql,args in pending:db.execute(sql,args)
    return add,skip

def restore(root,owner,path,apply=False):
    with tempfile.TemporaryDirectory(dir=root,prefix='.ahab-restore-') as tmp:
        stage=Path(tmp)
        with zipfile.ZipFile(path) as z:rows,files,groups=read_package(z,owner,root,stage)
        db=connect(root,apply);created=[]
        try:
            if not apply:
                readonly=db;db=sqlite3.connect(':memory:');db.row_factory=sqlite3.Row
                try:readonly.backup(db)
                finally:readonly.close()
                db.execute('PRAGMA foreign_keys=ON');db.execute('BEGIN')
            existing=0
            for k,info in files.items():
                p=local(root,k)
                if p.exists():
                    check(p.is_file() and sha(p)==info['sha256'],'目标存在同名不同内容的文件，已停止导入')
                    existing+=1
            for r in rows['user_skill_states']:
                if not any(s['id']==r['skill_id'] for s in rows['skills']):
                    check(db.execute('SELECT 1 FROM skills WHERE id=?',(r['skill_id'],)).fetchone(),'目标没有所需的内置技能')
                    if r['installed_version_id']:check(db.execute('SELECT 1 FROM skill_versions WHERE id=? AND skill_id=?',(r['installed_version_id'],r['skill_id'])).fetchone(),'目标缺少所需的技能版本')
            add,skip=compare_and_apply(db,rows)
            if apply:
                for k in files:
                    p=local(root,k)
                    if p.exists():continue
                    p.parent.mkdir(parents=True,exist_ok=True)
                    os.link(local(stage,k),p);created.append(p)
                db.commit()
            return dict(details(rows,files),groups=groups,added=add,skipped=skip,newFiles=len(files)-existing)
        except BaseException:
            db.rollback()
            for path in reversed(created): path.unlink(missing_ok=True)
            raise
        finally:db.close()

def main():
    _,mode,folder,user,filename,*groups=sys.argv
    root=Path(folder).resolve();path=Path(filename)
    check(mode in ('export','preview','import') and SAFE.fullmatch(user),'参数错误')
    if mode=='export':return pack(root,user,path,groups)
    return restore(root,user,path,mode=='import')

if __name__=='__main__':
    try:print(json.dumps(main(),ensure_ascii=False))
    except Invalid as err:print(json.dumps({'error':str(err)[:160]},ensure_ascii=False));sys.exit(2)
    except sqlite3.IntegrityError:print('{"error":"数据有重名或关联冲突，未覆盖已有内容"}');sys.exit(2)
    except Exception as err:print(json.dumps({'error':'备份读取或校验失败，未导入 · '+type(err).__name__},ensure_ascii=False));sys.exit(2)
