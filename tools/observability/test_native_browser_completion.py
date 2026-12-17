"""Execute the actual browser resource function with page/clock/IO doubles only."""
import json,subprocess,unittest
from pathlib import Path
class BrowserCompletion(unittest.TestCase):
 def test_stop_between_views_keeps_completion_within_existing_30_seconds(self):
  source=(Path(__file__).with_name('native-operator-browser.mjs')).read_text()
  function=source[source.index('async function resourceWindow() {'):source.index('\ntry {\n if(resourceControl)')]
  program=r'''
const vm=require('node:vm'),assert=require('node:assert/strict'),path=require('node:path');
const code=JSON.parse(process.argv[1]);
async function exercise(legacy) {
 let now=1000,ready=false,ended=false,endTime=0,evaluations=0,windowVisits=0;const handlers={},written={};
 const page={
  evaluate:async()=>++evaluations===1?{isGrafanaAdmin:false}:[{role:'Editor'}],
  on:(name,callback)=>{handlers[name]=callback;},
  goto:async(url,options)=>{
   assert.equal(options.timeout,15000);
   if(ready){windowVisits++;if(!ended){ended=true;endTime=now+100;}now+=14900;}
   const request={url:()=>url+'/api/ds/query',response:async()=>({status:()=>200,json:async()=>({results:{A:{frames:[{data:{values:[[1]]}}]}}})})};
   handlers.request(request);await handlers.requestfinished(request);
  },
  waitForTimeout:async(ms)=>{now+=ms;},
  screenshot:async(options)=>{assert.equal(options.timeout,5000);now+=100;}
 };
 const fs={
  readFileSync:()=>JSON.stringify({image:'fixed',prefix:'fixture',nodes:{},ids:{},host_pids:{},work:'private'}),
  appendFileSync:()=>{},
  writeFileSync:(file,data)=>{written[file]=JSON.parse(data);if(file.endsWith('resource-browser-ready.json'))ready=true;},
  existsSync:file=>file.endsWith('resource-start.json')?ready:file.endsWith('resource-end.json')?ended:false
 };
 const sandbox={assert,path,fs,Date:{now:()=>now},control:()=>{},setRole:()=>{},context:async()=>({newPage:async()=>page,close:async()=>{}}),signIn:async()=>{},origin:'https://fixture.invalid',resourceControl:'/control',output:'/out',result:{checks:{}}};
 let body=code;if(legacy)body=body.replace('      if(stopAtEnd&&fs.existsSync(end))return;','');
 await vm.runInNewContext('('+body+')',sandbox)();
 assert.equal(written['/control/resource-browser.json'].status,'PASS');
 return {windowVisits,afterEnd:now-endTime};
}
(async()=>{
 const old=await exercise(true),fixed=await exercise(false);
 assert.equal(old.windowVisits,3);assert.ok(old.afterEnd>30000);
 assert.equal(fixed.windowVisits,1);assert.ok(fixed.afterEnd<30000);
 console.log(JSON.stringify({scope:'offline actual resourceWindow function, no browser/native run',old,fixed}));
})().catch(error=>{console.error(error);process.exit(1);});
'''
  response=subprocess.run(['node','-e',program,json.dumps(function)],capture_output=True,text=True,timeout=10)
  self.assertEqual(response.returncode,0,response.stderr)
  result=json.loads(response.stdout);self.assertGreater(result['old']['afterEnd'],30000);self.assertLess(result['fixed']['afterEnd'],30000)
