"""Rebuild the checked-in fallback from docconvert's two OFL Noto subsets.

Run with Python and fontTools. Both inputs use 1000 units per em and simple
outlines. Preserve SC glyphs and layout tables wherever the two faces overlap.
"""
import gzip
import sys
from pathlib import Path

from fontTools import subset
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont


def build(module, output):
    font = TTFont(module / "testdata/fonts/NotoSansSC.ttf", recalcTimestamp=False)
    with gzip.open(module / "assets/CUPSWebCJKFallback-Regular.ttf.gz") as source:
        extra = TTFont(source)
    assert font["head"].unitsPerEm == extra["head"].unitsPerEm == 1000
    cmap = font.getBestCmap()

    def add(code, name, glyph, metrics, vertical):
        if code in cmap:
            return
        if name not in font["glyf"]:
            assert not glyph.isComposite()
            font["glyf"][name] = glyph
            font["hmtx"][name] = metrics
            font["vmtx"][name] = vertical
        for table in font["cmap"].tables:
            if table.format == 12 or (table.format == 4 and code < 0xFFFF):
                table.cmap[code] = name

    # A supplementary-plane ideograph used by legacy Chinese PowerPoint.
    code = 0x20B9F
    name = extra.getBestCmap()[code]
    add(code, "extra." + name, extra["glyf"][name],
        extra["hmtx"][name], extra["vmtx"][name])

    # Heavy wide-headed rightwards arrow used in older presentation bullets.
    pen = TTGlyphPen(None)
    pen.moveTo((60, 270))
    for point in [(60, 490), (520, 490), (520, 740), (950, 380),
                  (520, 20), (520, 270)]:
        pen.lineTo(point)
    pen.closePath()
    add(0x2794, "uni2794", pen.glyph(), (1000, 60), (1000, 140))
    # GB 2312 plus Latin, punctuation, symbols, kana, fullwidth characters
    # and common financial notation. No hinting or alternate glyph sets.
    common = {ord(ch) for lead in range(0xA1, 0xF8) for trail in range(0xA1, 0xFF)
              for ch in bytes([lead, trail]).decode("gb2312", errors="ignore")}
    common.update(map(ord, "〇零壹贰叁肆伍陆柒捌玖拾佰仟万亿圆整角分元貳參陸萬億圓臺稅發票號碼總額價錢銷購單位納證統編細體亞國愛歐灣爾紐組総織蘭複設長韓麥黒𠮟"))
    common.update(c for c in cmap if c < 0x3400 or 0xFE10 <= c <= 0xFFEF)
    options = subset.Options()
    options.hinting = False
    options.layout_features = []
    options.name_IDs = ["*"]
    options.name_languages = ["*"]
    subsetter = subset.Subsetter(options=options)
    subsetter.populate(unicodes=common)
    subsetter.subset(font)
    font.save(output)


if __name__ == "__main__":
    build(Path(sys.argv[1]), sys.argv[2])
