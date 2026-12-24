c={}
for i in range(1,2000001):
    k=f"w{i%5000}"; c[k]=c.get(k,0)+1
print(len(c),c["w42"])
