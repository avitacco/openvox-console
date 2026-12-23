"""An export in PE's format fitted to the 60 nodes, and what PE's documentation says each node gets (written apart from the importer)."""
import json,re,sys
R="00000000-0000-4000-8000-000000000000"
i=lambda n:"%08x-0000-4000-9000-000000000000"%n
def g(n,name,parent,rule,classes=None,**k):
    d=dict(name=name,id=n if isinstance(n,str) else i(n),parent=parent if isinstance(parent,str) else i(parent),environment="production",environment_trumps=False,rule=rule,classes=classes or {},variables={},last_edited="2026-02-20T02:36:17.776Z",serial_number=3); d.update(k); return d
F=lambda *p:["fact",*p]; T=lambda *p:["trusted",*p]
G=[g(R,"All Nodes",R,["and",["~","name",".*"]]),
 g(1,"PE Infrastructure",R,None,{"puppet_enterprise":{"puppet_master_host":"pe.example.com"}}),
 g(2,"PE Agent",1,["and",["~","name",".*"]],{"puppet_enterprise::profile::agent":{}}),
 g(3,"All Environments",R,["and",["~","name",".*"]]),
 g(4,"Production environment",3,["and",["~","name",".*"]],environment_trumps=True),
 g(10,"Web tier",R,["or",["and",["=",F("os","family"),"RedHat"],["or",["=",F("role"),"web"],["=",F("role"),"proxy"]]],["=","name","node03.fleet.test"],["=","name","node05.fleet.test"]],{"profile::web":{"port":8080,"secret":"hunter2-live"}},config_data={"nginx":{"port":8080}}),
 g(11,"Modern web",10,["and",[">=",F("os","release","major"),"9"]],{"profile::web":{"port":9090}},variables={"tier":"modern"}),
 g(20,"Databases",R,None,{"profile::db":{}}),
 g(21,"Gold databases",20,["and",["=",F("role"),"db"],["=",T("extensions","1.3.6.1.4.1.34380.1.2.1"),"gold"]],{"ntp":{"servers":["a"]}}),
 g(22,"Other databases",20,["and",["=",F("role"),"db"],["not",["=",T("extensions","1.3.6.1.4.1.34380.1.2.1"),"gold"]]]),
 g(30,"Not Linux",R,["and",["not",["=",F("kernel"),"Linux"]]],{"profile::windows":{"note":"cost \\$5"}}),
 g(31,"Early nodes",R,["or",["~","name","^node0[0-4]\\."]],{"baseline":{"level":"high"}})]
def match(r,name,f):
    o=r[0]
    if o=="and": return all(match(x,name,f) for x in r[1:])
    if o=="or": return any(match(x,name,f) for x in r[1:])
    if o=="not": return not match(r[1],name,f)
    if r[1]=="name": v=name
    else:
        v=f if r[1][0]=="fact" else f.get("trusted",{})
        for s in r[1][1:]: v=v.get(s) if isinstance(v,dict) else None
    if v is None: return False
    if o=="=": return str(v)==str(r[2])
    if o=="~": return re.search(r[2],str(v)) is not None
    try: a,b=float(v),float(r[2])
    except ValueError: return False
    return {">":a>b,">=":a>=b,"<":a<b,"<=":a<=b}[o]
by={x["id"]:x for x in G}
def line(x):
    out=[x]
    while x["parent"]!=x["id"]: x=by[x["parent"]]; out.append(x)
    return out
def expected(name,f):
    """A group holds the nodes matching its rule and its ancestors'; a group without a rule holds none but passes down what it sets."""
    classes,variables,data={}, {}, {}
    ins=[x for x in G if x["rule"] and all(a["rule"] is None or match(a["rule"],name,f) for a in line(x)) and not any(a["name"]=="PE Infrastructure" for a in line(x))]
    for x in sorted(ins,key=lambda x:len(line(x))):
        for a in reversed(line(x)):
            for c,p in a["classes"].items(): classes.setdefault(c,{}).update(p)
            variables.update(a["variables"])
            for c,p in a.get("config_data",{}).items():
                for k,v in p.items(): data[c+"::"+k]=v
    return json.loads(json.dumps(dict(classes=classes,parameters=variables,data=data)).replace("\\\\$","$"))
if __name__=="__main__": json.dump(G,open(sys.argv[1],"w"),indent=1)
