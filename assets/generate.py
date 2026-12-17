M = ["XXXXXXXXXXXX","XXXXXXXXXXXX","XXX..XX..XXX","XX...XX...XX","XX...XX...XX","XX...XX...XX","LLLLLLLLLLLL","lLlLlLlLlLlL"]
grad = ["#ffe45c","#ffd23a","#ffb02e","#ff8a1f","#f2601a","#d8391a"]
def rect(x,y,w,h,c): return f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="{c}"/>'
o=['<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="256" height="256" shape-rendering="crispEdges">']
o+= [rect(0,0,16,16,"#17171a"),rect(0,0,16,1,"#5a5a62"),rect(0,0,1,16,"#4a4a52"),rect(0,15,16,1,"#0a0a0c"),rect(15,0,1,16,"#101012"),rect(1,1,14,14,"#25252a")]
for r,row in enumerate(M):
    for c,ch in enumerate(row):
        pass
for r,row in enumerate(M):
    for c,ch in enumerate(row):
        x,y=2+c,3+r
        if ch=="X": o.append(rect(x,y,1,1,grad[r]))
        elif ch=="." and r==4: o.append(rect(x,y,1,1,"#4a1a14"))
        elif ch=="." and r==5: o.append(rect(x,y,1,1,"#a82410"))
        elif ch=="L": o.append(rect(x,y,1,1,"#ff6a14"))
        elif ch=="l": o.append(rect(x,y,1,1,"#ffb02e" if (c//2)%2==0 else "#d8391a"))
for x in range(2,14):
    o.append(rect(x,13,1,1,"#f5c400" if (x//2)%2==0 else "#111"))
o.append("</svg>")
open("bridge.svg","w").write("\n".join(o))
