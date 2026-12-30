"""Builds every Melopet logo asset from the brand artwork (requires Pillow).

    python3 tool/make_icons.py --from /path/to/logo.png   # artwork: pink on a near-white background
    python3 tool/make_icons.py                            # rebuild icons from assets/images/logo.png
"""
import argparse
import os

from PIL import Image, ImageDraw

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RES = os.path.join(ROOT, "android", "app", "src", "main", "res")
LOGO = os.path.join(ROOT, "assets", "images", "logo.png")

PINK = (252, 153, 187)  # the logo's own pink (#FC99BB)


def cut_out(path):
    """Removes the near-white background and trims to the artwork."""
    src = Image.open(path).convert("RGB")
    bg_g = src.getpixel((4, 4))[1]
    # pink differs from the background mostly in green, so green gives the coverage
    lut = []
    for g in range(256):
        a = (bg_g - g) / (bg_g - PINK[1])
        lut.append(0 if a < 0.08 else 255 if a > 0.92 else round(a * 255))
    alpha = src.getchannel("G").point(lut)
    out = Image.new("RGBA", src.size, PINK + (0,))
    out.putalpha(alpha)
    return out.crop(alpha.getbbox())


def fit(logo, size, share, background=None, radius=0.0):
    """Centres the logo on a square canvas, taking `share` of its width."""
    canvas = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    if background:
        ImageDraw.Draw(canvas).rounded_rectangle([0, 0, size - 1, size - 1], radius=int(size * radius), fill=background)
    k = size * share / max(logo.size)
    mark = logo.resize((max(1, round(logo.width * k)), max(1, round(logo.height * k))), Image.LANCZOS)
    canvas.alpha_composite(mark, ((size - mark.width) // 2, (size - mark.height) // 2))
    return canvas


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--from", dest="src")
    args = ap.parse_args()

    if args.src:
        logo = cut_out(args.src)
        logo.save(LOGO, optimize=True)
        logo.save(os.path.join(ROOT, "..", "backend", "site", "logo.png"), optimize=True)
    else:
        logo = Image.open(LOGO).convert("RGBA")
    white = (255, 255, 255, 255)

    for folder, px in {"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192}.items():
        fit(logo, px, 0.88, white, 0.22).save(os.path.join(RES, f"mipmap-{folder}", "ic_launcher.png"))
    # Android status bar icons must be a white silhouette on transparent
    silhouette = Image.new("RGBA", logo.size, (255, 255, 255, 0))
    silhouette.putalpha(logo.getchannel("A"))
    for folder, px in {"mdpi": 24, "hdpi": 36, "xhdpi": 48, "xxhdpi": 72, "xxxhdpi": 96}.items():
        path = os.path.join(RES, f"drawable-{folder}")
        os.makedirs(path, exist_ok=True)
        fit(silhouette, px, 1.0).save(os.path.join(path, "ic_stat_melopet.png"))

    web = os.path.join(ROOT, "web")
    if os.path.isdir(web):
        fit(logo, 64, 0.96, white, 0.2).save(os.path.join(web, "favicon.png"))
        for px in (192, 512):
            fit(logo, px, 0.88, white, 0.22).save(os.path.join(web, "icons", f"Icon-{px}.png"))
            fit(logo, px, 0.68, white).save(os.path.join(web, "icons", f"Icon-maskable-{px}.png"))
    fit(logo, 180, 0.88, white).save(os.path.join(ROOT, "..", "backend", "site", "icon.png"))
    print("icons generated")


if __name__ == "__main__":
    main()
