"""Drive the running compiled receiver with a synthesized signal, not a real mic."""
import json, ssl, sys, time, math, array, http.client, pathlib, os
addr=sys.argv[1]
port=int(sys.argv[2])
pin=sys.stdin.readline().strip()
cert=pathlib.Path.home()/'Library/Application Support/PhoneMic'/addr/'public'/('PhoneMic-'+addr+'.cer')
ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
ctx.load_verify_locations(cadata=cert.read_bytes())
c=http.client.HTTPSConnection(addr,port,context=ctx,timeout=3)
def post(path,token,data=b'',seq=0):
    c.request('POST','/'+path,data,headers={'Origin':f'https://{addr}:{port}','X-Phone-Key':token,'X-Sequence':str(seq)})
    r=c.getresponse()
    msg=r.read()
    assert r.status in [200,204],(r.status,path)
    return json.loads(msg) if msg else None
info=post('pair',pin)
assert not info['busy'],'In use, test will not interrupt'
assert not info['driver'],'This test is for the meter-only path'
session=post('start',info['key'])
assert not session['driver']
id=session['session']
try:
    start=time.monotonic()
    p=array.array('h',[int(math.sin(i*2*math.pi*400/48000)*7500) for i in range(1920)]).tobytes()
    for i in range(75):
        post('audio',id,p,i)
        time.sleep(max(0,start+(i+1)*0.04-time.monotonic()))
    result=post('alive',id)
    print('3s network loopback:',result)
    assert result['frames']==144000 and result['played']==0
finally:
    post('stop',id);c.close()
