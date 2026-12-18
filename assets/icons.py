# Pixel icons for Boomer Map Manager (folded map with a route) and FPS Bridge (crosshair over a bridge),
# in the same 16x16 bevelled-frame style as the earlier Doom WAD Manager / doom-bridge logos.
import sys
def rect(x,y,w,h,c): return f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="{c}"/>'
FIRE = ["#ffe45c","#ffd23a","#ffb02e","#ff8a1f","#f2601a","#d8391a","#b02416","#8c1a12","#6e130d","#5a0f0a"]
def frame():
    return [rect(0,0,16,16,"#17171a"),rect(0,0,16,1,"#5a5a62"),rect(0,0,1,16,"#4a4a52"),
            rect(0,15,16,1,"#0a0a0c"),rect(15,0,1,16,"#101012"),rect(1,1,14,14,"#25252a")]
def hazard(y=13):
    return [rect(x,y,1,1,"#f5c400" if (x//2)%2==0 else "#111") for x in range(2,14)]
def svg(body, size=256):
    return "\n".join([f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="{size}" height="{size}" shape-rendering="crispEdges">']+body+["</svg>"])

# Map: three panels, the middle one folded back (darker, shifted down a pixel); a dotted route
# runs from the lower left to an X. Legend: 1/2/3 = panel, '.' = route, 'x' = target, ' ' = none.
MAP = [
 "1111    3333",
 "11112222oooo",
 "1111222.oxxo",
 "11112.22oxxo",
 "1111.222oooo",
 "11.12222333 ",
 "1.112222333 ",
 "    2222    ",
]
def bmm():
    o=frame()
    for r,row in enumerate(MAP):
        for c,ch in enumerate(row):
            x,y=2+c,3+r
            if ch==" ": continue
            o.append(rect(x+1,y+1,1,1,"#0a0a0c"))
    for r,row in enumerate(MAP):
        for c,ch in enumerate(row):
            x,y=2+c,3+r
            g=FIRE[r]
            if ch=="1": o.append(rect(x,y,1,1,g))
            elif ch=="3": o.append(rect(x,y,1,1,g))
            elif ch=="2": o.append(rect(x,y,1,1,FIRE[min(r+2,9)]))
            elif ch==".": o.append(rect(x,y,1,1,"#17171a"))
            elif ch=="x": o.append(rect(x,y,1,1,"#17171a"))
            elif ch=="o": o.append(rect(x,y,1,1,FIRE[r]))
    # fold creases

    return svg(o+hazard())

# Crosshair over a bridge. 'X' crosshair (fire gradient by row), 'D' deck, 'P' pier/arch.
FPS = [
 "...XXXXXX...",
 "..X..XX..X..",
 ".X........X.",
 ".XXX....XXX.",
 ".X........X.",
 "..X..XX..X..",
 "...XXXXXX...",
 "DDDDDDDDDDDD",
 "PP..PPPP..PP",
 "P....PP....P",
]
def fps():
    o=frame()
    for r,row in enumerate(FPS):
        for c,ch in enumerate(row):
            if ch in "DP" and r<9: o.append(rect(2+c+1,3+r+1,1,1,"#0a0a0c"))
    for r,row in enumerate(FPS):
        for c,ch in enumerate(row):
            x,y=2+c,3+r
            if ch=="X": o.append(rect(x,y,1,1,FIRE[r]))
            elif ch=="D": o.append(rect(x,y,1,1,"#ff6a14"))
            elif ch=="P": o.append(rect(x,y,1,1,"#d8391a"))
    return svg(o+hazard())


import struct, subprocess, os
def png(svgtext, size, out):
    subprocess.run(["rsvg-convert","-w",str(size),"-h",str(size),"-o",out], input=svgtext.encode(), check=True)
def ico(svgtext, sizes, out):
    pngs=[]
    for s in sizes:
        png(svgtext, s, out+".tmp"); pngs.append(open(out+".tmp","rb").read()); os.remove(out+".tmp")
    head=struct.pack("<HHH",0,1,len(pngs)); off=6+16*len(pngs); dirs=b""
    for s,d in zip(sizes,pngs):
        dirs+=struct.pack("<BBBBHHII",s%256,s%256,0,0,1,32,len(d),off); off+=len(d)
    open(out,"wb").write(head+dirs+b"".join(pngs))

# Run from the repository root: python3 assets/icons.py   (needs rsvg-convert)
if __name__=="__main__":
    s=fps()
    open("assets/logo.svg","w").write(s+"\n")
    png(s,256,"assets/logo.png"); png(s,64,"internal/gui/icon.png")
