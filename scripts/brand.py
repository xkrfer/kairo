"""Refresh the checked-in macOS artwork after editing the original PNGs.

Requires Pillow and imagequant only when regenerating the assets.
"""

from pathlib import Path

import imagequant
from PIL import Image


brand = Path(__file__).resolve().parents[1] / "assets" / "brand"
source = Image.open(brand / "app-icon.png").convert("RGBA")
sizes = []
for width in (32, 64, 128, 256, 512, 1024):
    icon = source.resize((width, width), Image.Resampling.LANCZOS)
    if width >= 128:
        icon = imagequant.quantize_pil_image(icon, dithering_level=0.4)
    sizes.append(icon)
source.save(brand / "Kairo.icns", append_images=sizes)

# The About view decodes the logo at 128 pixels, including on Retina.
logo = Image.open(brand / "logo.png")
logo.resize((128, 128), Image.Resampling.LANCZOS).save(brand / "logo-128.png", optimize=True)
