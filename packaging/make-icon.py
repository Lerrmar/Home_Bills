"""Generate Windows icon from the existing original Home Bills mascot (Pillow)."""
from PIL import Image, ImageDraw
from pathlib import Path
root=Path(__file__).resolve().parents[1]
sprite=Image.open(root/'frontend/src/kvitan.webp').convert('RGBA')
head=sprite.crop((100,5,390,250))
head.thumbnail((206,206),Image.Resampling.LANCZOS)
im=Image.new('RGBA',(256,256));d=ImageDraw.Draw(im)
d.rounded_rectangle((5,5,250,250),radius=55,fill='#79bfa4',outline='#191711',width=8)
im.alpha_composite(head,((256-head.width)//2,(256-head.height)//2))
im.save(root/'packaging/HomeBills.ico',sizes=[(16,16),(24,24),(32,32),(48,48),(64,64),(128,128),(256,256)])
im.save(root/'packaging/HomeBills.png')
# Inno wizard illustration: original mascot, mint paper palette.
wizard=Image.new('RGB',(164,314),'#79bfa4')
cat=sprite.crop((0,0,480,480));cat.thumbnail((155,155));wizard.paste(cat,((164-cat.width)//2,80),cat)
wizard.save(root/'packaging/wizard.bmp')
