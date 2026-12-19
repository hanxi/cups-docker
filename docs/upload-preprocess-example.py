#!/usr/bin/env python3
# cups-web 上传预处理钩子示例：单文件，不用 wrapper。
# chmod +x 后把本文件绝对路径填进 upload_preprocess_cmd；唯一参数是落盘文件的绝对路径。
# 依赖 pikepdf 由部署方自己装好（Docker 官方镜像默认没有），缺依赖 fail-open。
# 契约：命中同目录临时文件 + os.replace 原子替换；没命中一个字节不动、exit 0；真出错才非 0。
import io
import os
import re
import sys
from collections import namedtuple

import pikepdf

AREA_RATIO, OVERLAP_RATIO, EDGE_RATIO = 0.06, 0.10, 0.10
SHRINK_RATIO, MIN_CONF, MAX_PAGES = 0.95, 70, 40
W, H = 595, 842
NUM = r'[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?'
TOKEN = re.compile(rb'(' + NUM.encode() + rb')|(/[^\s/\[\]<>()]+)|([A-Za-z*\'"]+)')
DRAW_OPS = set('m l c v y h re S s f F f* B B* b b* n W W*'.split())
Rect = namedtuple('Rect', 'x0 y0 x1 y1')

def area(r): return max(0.0, r.x1-r.x0) * max(0.0, r.y1-r.y0)

def inter(a, b):
    x0, y0 = max(a.x0, b.x0), max(a.y0, b.y0)
    x1, y1 = min(a.x1, b.x1), min(a.y1, b.y1)
    return (x1-x0)*(y1-y0) if x1 > x0 and y1 > y0 else 0.0

def ctm_mul(m, n):
    a,b,c,d,e,f = m; A,B,C,D,E,F = n
    return (a*A+b*C, a*B+b*D, c*A+d*C, c*B+d*D, e*A+f*C+E, e*B+f*D+F)

def ctm_apply(m, x, y):
    a,b,c,d,e,f = m
    return (a*x+c*y+e, b*x+d*y+f)

def page_images(pg, height):
    """走内容流的 CTM 栈，算出每个图像 XObject 的绘制矩形。"""
    xo = pg.get('/Resources', {}).get('/XObject', {})
    c = pg.get('/Contents')
    data = (b'' if c is None else b'\n'.join(x.read_bytes() for x in c)
            if isinstance(c, pikepdf.Array) else c.read_bytes())
    ctm, stack, nums, name = (1.,0.,0.,1.,0.,0.), [], [], None
    items, ops = [], set()
    for m in TOKEN.finditer(data):
        num, nm, op = m.groups()
        if num: nums.append(float(num)); continue
        if nm: name = nm.decode('latin1'); continue
        o = op.decode('latin1'); ops.add(o)
        if o == 'q': stack.append(ctm)
        elif o == 'Q': ctm = stack.pop() if stack else (1.,0.,0.,1.,0.,0.)
        elif o == 'cm' and len(nums) >= 6: ctm = ctm_mul(tuple(nums[-6:]), ctm)
        elif o == 'Do' and name:
            obj = xo.get(pikepdf.Name(name)) if xo else None
            if obj is not None and obj.get('/Subtype') == pikepdf.Name('/Image'):
                pts = [ctm_apply(ctm, x, y) for x in (0,1) for y in (0,1)]
                xs, ys = [p[0] for p in pts], [p[1] for p in pts]
                r = Rect(min(xs), height-max(ys), max(xs), height-min(ys))
                items.append((obj, (int(obj.get('/Width',0)), int(obj.get('/Height',0))), r, area(r)))
        nums, name = [], None
    return items, bool({'BT','Tj','TJ'} & ops), len(ops & DRAW_OPS)

def analyze(pdf):
    """几何指纹打分：主图之外「小图 + 留白 + 靠边」算一处水印标记。"""
    meta = {}
    try:
        for k, v in pdf.docinfo.items(): meta[str(k)] = str(v)
        xmp = pdf.Root.get('/Metadata')
        if xmp is not None: meta['xmp'] = xmp.read_bytes().decode('utf-8','ignore')
    except Exception: pass
    pages, uris = [], []
    for pg in pdf.pages:
        mb = list(pg.get('/MediaBox', [0,0,W,H]))
        pw, ph = float(mb[2])-float(mb[0]), float(mb[3])-float(mb[1])
        items, has_text, n_draw = page_images(pg, ph)
        links = []
        for an in (pg.get('/Annots', []) or []):
            try: links.append(str((an.get('/A',{}) or {}).get('/URI') or ''))
            except Exception: pass
        uris.extend(links)
        main = max(items, key=lambda it: it[3]) if items else None
        marks = []
        if main:
            ma, short = main[3] or 1, min(pw, ph)
            for it in items:
                if it is main: continue
                ra, r = it[3], it[2]
                ov = inter(r, main[2]) / (ra or 1)
                edge = min(r.x0, r.y0, pw-r.x1, ph-r.y0)
                if ra <= ma*AREA_RATIO and ov <= OVERLAP_RATIO and edge <= short*EDGE_RATIO:
                    marks.append(it)
        pages.append({'main':main,'marks':marks,'links':links,'text':int(has_text),
                      'draw':n_draw,'shrink':main[3]/(pw*ph) if main else 1})
    n = len(pages)
    consistency = sum(1 for p in pages if p['marks'])/n if n else 0
    blob = (' '.join(uris)+' '+' '.join(map(str,meta.values()))).lower()
    score = 60 if consistency >= 0.8 else (30 if consistency >= 0.5 else 0)
    score += 15 if any(p['links'] for p in pages) else 0
    score += 10 if 'camscanner' in blob else 0
    score += 10 if any(p['shrink'] < SHRINK_RATIO for p in pages if p['main']) else 0
    score += 5 if all(p['text']==0 and p['draw']==0 for p in pages) else 0
    if n > 1 and consistency == 1.0: score += 5
    return pages, min(100, score), n

def main_jpeg(p):
    """主图是原始 JPEG 就直接搬，不重编码；不是就放弃处理。"""
    obj = p['main'][0]
    flt = obj.get('/Filter')
    if flt is not None and pikepdf.Name('/DCTDecode') not in (
            [flt] if isinstance(flt, pikepdf.Name) else list(flt)): return None
    data = obj.read_raw_bytes()
    return (data, p['main'][1]) if data.startswith(b'\xff\xd8') else None

def rebuild(imgs):
    """白名单重建：每页只留一张主图，等比居中，注解/XObject 全丢。"""
    out = pikepdf.Pdf.new()
    for data, (w,h) in imgs:
        pg = out.add_blank_page(page_size=(W,H))
        s = min(W/w, H/h); rw, rh = w*s, h*s; x0, y0 = (W-rw)/2, (H-rh)/2
        st = out.make_indirect(pikepdf.Stream(out, data))
        st.Type = pikepdf.Name('/XObject'); st.Subtype = pikepdf.Name('/Image')
        st.Width, st.Height = w, h
        st.ColorSpace = pikepdf.Name('/DeviceRGB'); st.BitsPerComponent = 8
        st.Filter = pikepdf.Name('/DCTDecode')
        pg.Resources = out.make_indirect(pikepdf.Dictionary(XObject=pikepdf.Dictionary({'/_Im0': st})))
        content = f'q\n{rw:.4f} 0 0 {rh:.4f} {x0:.4f} {H-y0-rh:.4f} cm\n/_Im0 Do\nQ\n'
        pg.Contents = out.make_indirect(pikepdf.Stream(out, content.encode('ascii')))
    buf = io.BytesIO(); out.save(buf); out.close()
    return buf.getvalue()

def check_result(data, n):
    pdf = pikepdf.open(io.BytesIO(data))
    try:
        assert len(pdf.pages) == n, '页数不一致'
        for pg in pdf.pages:
            assert not pg.get('/Annots'), '仍有 /Annots'
            assert len(pg.get('/Resources',{}).get('/XObject',{})) <= 1, '图像多于 1'
    finally: pdf.close()

def replace_atomic(path, data):
    tmp = f'{path}.hooktmp.{os.getpid()}'
    try:
        with open(tmp,'wb') as f:
            f.write(data); f.flush(); os.fsync(f.fileno())
        os.replace(tmp, path)
    finally:
        if os.path.exists(tmp):
            try: os.remove(tmp)
            except OSError: pass

def main():
    if len(sys.argv) != 2:
        print('hook error: want exactly one absolute path', file=sys.stderr); return 1
    path = sys.argv[1]
    if not os.path.isabs(path) or not os.path.isfile(path):
        print(f'hook error: invalid path: {path}', file=sys.stderr); return 1
    try:
        pdf = pikepdf.open(path)
        try:
            pages, score, n = analyze(pdf)
            if score < MIN_CONF or n > MAX_PAGES:
                return 0  # 没命中：一个字节不动；0 只表示正常结束，不代表改了文件
            imgs = []
            for p in pages:
                if p['main']:
                    im = main_jpeg(p)
                    if im: imgs.append(im)
        finally: pdf.close()
        if not imgs: return 0
        data = rebuild(imgs)
        check_result(data, len(imgs))
        replace_atomic(path, data)
        return 0  # 命中也 0；改没改由后端按前后字节数写日志
    except Exception as e:
        print(f'hook error: {type(e).__name__}: {e}', file=sys.stderr)
        return 1

if __name__ == '__main__':
    sys.exit(main())
