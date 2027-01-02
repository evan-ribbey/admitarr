'use strict';
const el = selector => document.querySelector(selector);
const brand = document.body.dataset;
const provider = brand.provider;
const controls = el('#controls');
const notice = el('#notice');
let enrollment, enrollmentTimer, enrollmentUntil, enrollmentOpened=false, invitation = location.hash.slice(1);
// Keep only the public record ID across reloads, never the bearer secret.
// Bind recovery before redemption, even if the response and cookie are lost.
function bindInvite(id){
  inviteID=/^[A-Z2-7]{26}$/.test(id)?id:'invalid';
  history.replaceState({inviteID},'','/');
}
let inviteID=history.state?.inviteID;
if(invitation) bindInvite(invitation.split('.')[0]);
// A new invitation in this same tab changes only the fragment. Start with fresh in-memory state.
window.addEventListener('hashchange',()=>{if(location.hash.length>1) location.reload();});
let retryAt=0;
let state, timer, deadline, busy=false, recovering=false, failures=0;

function forgetEnrollment(){
  clearTimeout(enrollmentTimer);
  enrollment=undefined;
}
function openEnrollment(){
  if(!enrollment || Date.now()>=enrollmentUntil) return unavailable();
  // noopener also returns null on success. Let the guest explicitly retry
  // this one-time handoff from memory without redeeming the invitation again.
  window.open(enrollment,'_blank','noopener,noreferrer');
  enrollmentOpened=true;
  draw(state,viewed);
  // The setup button was replaced. Announce the new instructions and
  // leave the retry button next in the keyboard order.
  el('h1').focus();
}
function unavailable(changed=false){
  clearTimeout(timer);
  resetSeerr();
  forgetEnrollment();
  const hadState=!!state;
  state=invitation=undefined;
  recovering=false;
  el('#steps').hidden=true;
  el('#label').textContent='Guest invitation';
  el('#footer').textContent='Private screening';
  if(!inviteID && !hadState){
    show('Have an invitation?', 'Open the full link your host sent you. If you already started, use the same browser to pick up where you left off.');
    return;
  }
  if(changed && inviteID && !hadState){
    show('Reopen your invitation','Open the original link in the browser where you started. On another device, use the same link and choose Continue setup to follow the guide without saving progress.');
    return;
  }
  show(changed?'Setup changed in another tab':'Invitation unavailable',
    changed?'Continue in the other tab. To switch guests, reopen the invitation you want to use.':'This link may have expired or been revoked. Open the latest link from your host or ask for a new one.');
}

async function api(path, data, probe=false){
  const headers={};
  if(inviteID && path!=='redeem') headers['X-Admitarr-Invite']=inviteID;
  const options={headers,redirect:'error',signal:AbortSignal.timeout(15000)};
  if(data){
    options.method='POST';
    headers['Content-Type']='application/json';
    headers['X-Admitarr']='1';
    options.body=JSON.stringify(data);
  }
  const response=await fetch('/api/'+path,options);
  if(probe) return response;
  if(response.status===412||response.status===401){
    unavailable(response.status===412);
    return null;
  }
  return response;
}

// Reconcile an uncertain write with a read. Never replay redemption,
// confirmation, TV approval or Seerr authentication on a network failure.
function recover(delay){
  recovering=true;
  notice.textContent='Connection interrupted. Checking saved progress…';
  if(!el('#retry')) action('Retry',()=>{failures=0;request();}).id='retry';
  failures++;
  if(failures<=5){
    const backoff=Math.min(30000,1500*2**failures)+Math.random()*500;
    retryAt=Date.now()+Math.max(delay,backoff);
    resumeRecovery();
  }else notice.textContent='Check your connection, then choose Retry to load your saved progress.';
}

function resumeRecovery(){
  if(document.hidden || failures>5)return;
  clearTimeout(timer);
  timer=setTimeout(()=>request(),Math.max(0,retryAt-Date.now()));
}

function action(text, run, primary=false) {
  const link = typeof run === 'string';
  const item = document.createElement(link?'a':'button');
  item.textContent=text.replace(/ ↗$/,'');
  if(text.endsWith(' ↗')){
    item.dataset.external='true';
    item.setAttribute('aria-label',item.textContent+' (opens in a new tab)');
  }
  if(primary) item.className='primary';
  if(link){item.href=run; item.target='_blank'; item.rel='noopener noreferrer';}
  else item.onclick=run;
  controls.append(item);
  return item;
}
function show(title, body) {
  el('article').classList.remove('complete');
  document.title=title+' · '+brand.site;
  notice.classList.remove('error');
  controls.replaceChildren();
  notice.textContent='';
  el('h1').textContent=title;
  el('#body').textContent=body;
}
function help(label, text){
  const panel=document.createElement('details');
  const summary=document.createElement('summary');
  summary.textContent=label;
  const body=document.createElement('p');
  body.textContent=text;
  panel.append(summary,body);
  controls.append(panel);
  return panel;
}
let viewed, checking=false, queued;
function navigate(delta,skip=false){
  if(busy){
    if(checking) queued={step:viewed,delta,skip};
    return;
  }
  if(state.guide){
    draw({...state,step:viewed+delta});
  }else if(delta<0 || viewed<state.step){
    // Review instructions without rewriting earlier evidence or rerunning checks.
    draw(state,viewed+delta);
  }else{
    request(skip?'skip':'next');
  }
}

function navigation(step){
  const row=document.createElement('div');
  row.className='navigation';
  if(step>0) row.append(action('Back',()=>navigate(-1)));
  if(step<4){
    const current=!state.guide && step===state.step;
    let label=step===3?'Finish':'Next';
    if(current && step===1) label='I see my library';
    if(current && step===2) label='My TV is connected';
    row.append(action(label,()=>navigate(1)));
  }
  // Keep the manual fallback ahead of optional sign-in troubleshooting.
  controls.insertBefore(row,step<2?controls.querySelector('details'):null);
}

function draw(s,step=s.step){
  clearTimeout(timer);
  resetSeerr();
  const sameStep=viewed===step;
  viewed=step;
  const reviewing=step<s.step;
  state=s;
  if(!s.guide) bindInvite(s.inviteID);
  recovering=false;
  if(!sameStep) failures=0;
  if(s.step===4 || s.evidence[0]==='credential-present' || (step>0 && enrollmentOpened)) forgetEnrollment();
  const steps=el('#steps');
  steps.hidden=false;
  [...steps.children].forEach((item,i)=>{
    item.removeAttribute('aria-current');
    item.className='';
    item.removeAttribute('aria-label');
    if(i===step) item.setAttribute('aria-current','step');
    if(i<step){
      const skipped=s.evidence[i]==='skipped';
      item.className=skipped?'skipped':'done';
      item.setAttribute('aria-label',item.textContent+(skipped?', skipped':s.guide||s.evidence[i]==='manual'?', reviewed':', complete'));
    }
  });
  el('#label').textContent=step===4?'End of guide':'Step '+(step+1)+' of 4';
  el('#footer').textContent=s.guide?'Setup guide · Progress not saved':'Guest · '+s.name;
  const skip=()=>action(step===2?'Skip TV setup':'Skip for now',()=>navigate(1,true)).className='quiet';
  const emailHelp='In '+provider+', choose “Other ways to sign in”. If you see “Email me a login code”, choose it and enter the code there. Then choose “Add passkey”. If email isn’t offered or no code arrives, ask your host for help.';
  if(step===0){
    const passkey='A passkey lets you sign in without a password. Use your face, fingerprint or screen lock when your device asks.';
    if(enrollment && s.provisioned && !enrollmentOpened){
      show('Create your passkey',passkey+'\n\nIn '+provider+', choose “Sign in”, then “Add passkey”. Come back here after you save it.');
      action('Set up '+provider+' ↗',openEnrollment,true);
    }else if(enrollment && s.provisioned){
      show('Finish signing in','In the '+provider+' tab, choose “Add passkey”. Once it’s saved, come back and choose Next.\n\nNo tab opened? Allow pop-ups for this site and try again below.');
      action('Try opening setup again ↗',openEnrollment,true);
      action('Open '+provider+' ↗',s.pocket);
    }else if(s.provisioned){
      show('Finish signing in','Return to the '+provider+' tab and choose “Add passkey”. Once it’s saved, come back and choose Next. If you closed the tab, try signing in below.');
      action('Open '+provider+' ↗',s.pocket,true);
    }else{
      show(s.guide?'Continue setup':'Use your '+provider+' account',
        passkey+'\n\nAlready set up? Choose Next. If you’re unsure, try signing in with '+provider+' first.');
      action('Open '+provider+' ↗',s.pocket,true);
    }
    help('No passkey or sign-in code?',emailHelp);
    help('Canceled a prompt or seeing another device?', 'Return to '+provider+' and choose “Add passkey” again. Choose this device or your usual password manager. Only enter your PIN in your device’s own prompt. Never send a code or PIN to your host.');
    if(s.check && !reviewing){
      notice.textContent='Checking automatically. Already saved your passkey? Choose Next.';
      action('Check passkey',()=>request('check')).className='quiet recheck';
      if(!sameStep) deadline=Date.now()+300000;
      schedule();
    }
  }else if(step===1){
    show('Sign in to Jellyfin','Choose “'+provider+'” in Jellyfin. Unlock your device if asked. When you see your movies and shows, come back to this tab.');
    action('Open Jellyfin ↗',s.jellyfin,true);
    help('I see a password box','Look for the “'+provider+'” sign-in button instead. If you don’t see it, ask your host where to sign in. Never type your device PIN into a password box.');
    help('I can’t use my passkey','Choose Back to review sign-in options. A passkey saved on another device might not be available here.');
    help('This isn’t my account','Sign out of the other account in Jellyfin and '+provider+', then try again. Only approve a device you recognize.');
    const message='I signed in to '+provider+', but Jellyfin says I don’t have access. Could you check my account?';
    const denied=help('Jellyfin says I don’t have access','Send this message privately to your host. Leave out your invitation link and any codes.\n\n'+message);
    if(navigator.clipboard){
      const copy=action('Copy message',async()=>{
        try{await navigator.clipboard.writeText(message);copy.textContent='Message copied';}
        catch{copy.textContent='Select and copy the message above';}
      });
      denied.append(copy);
    }
    if(s.observe && !reviewing){
      notice.textContent='Checking automatically for your Jellyfin sign-in.';
      action('Check sign-in',()=>request('check')).className='quiet recheck';
      if(!sameStep) deadline=Date.now()+300000;
      schedule();
    }

  }else if(step===2){
    show('Connect your TV','On your TV, open Jellyfin and choose Quick Connect. Enter the server address below if asked.\n\nOn your phone, enter the six characters from your own TV. You can skip this if you’re watching on another device.');
    const server=document.createElement('div');
    server.className='server';
    const title=document.createElement('strong');
    title.textContent='Server address';
    const address=document.createElement('span');
    address.textContent=s.jellyfin;
    server.append(title,address);
    const label=document.createElement('label');
    label.htmlFor='code';
    label.textContent='Code from your TV';
    const code=document.createElement('input');
    code.id='code';
    code.placeholder='TV code';
    code.maxLength=12;
    code.autocomplete='off';
    code.autocapitalize='characters';
    code.setAttribute('autocorrect','off');
    code.spellcheck=false;
    code.enterKeyHint='go';
    code.setAttribute('aria-describedby','notice');
    controls.append(server,label,code);
    const review=action('Review in Jellyfin ↗',()=>{
      const value=code.value.replace(/\s/g,'');
      if(!/^[0-9A-Za-z]{6}$/.test(value)){
        code.setAttribute('aria-invalid','true');
        notice.classList.add('error');
        notice.textContent='Enter the six characters shown on your TV.';
        code.focus();
        return;
      }
      if(busy){notice.textContent='Please try again in a moment.';return;}
      if(s.tvEnabled && !reviewing) request('tv-start');
      window.open(s.jellyfin+'/web/#/quickconnect?code='+encodeURIComponent(value),'_blank','noopener,noreferrer');
      notice.textContent='Approve in Jellyfin. When your TV shows your library, return here and confirm the connection. If no tab opened, allow pop-ups and try again.';
    },true);
    const help=document.createElement('details');
    const summary=document.createElement('summary');
    summary.textContent='Can’t open Quick Connect?';
    const hint=document.createElement('p');
    hint.textContent='On a device where you’re signed in to Jellyfin, go to Settings → Quick Connect. Enter the code on your TV and approve only your own device. If Quick Connect is missing, ask your host for help.';
    help.append(summary,hint);
    controls.append(help);
    code.oninput=()=>{
      if(code.hasAttribute('aria-invalid')){
        code.removeAttribute('aria-invalid');
        notice.classList.remove('error');
        notice.textContent='';
      }
    };
    code.onkeydown=e=>{if(e.key==='Enter'&&!e.isComposing) review.click();};
    if(s.tvState && !reviewing) updateTV();
    if(!reviewing && !s.guide && !s.televisions?.length) skip();
  }else if(step===3){
    const bridge=s.seerrBridge && !reviewing;
    const manual='Use Seerr to request movies and shows. Open Seerr and choose Jellyfin Quick Connect. Enter the code from Seerr in Jellyfin under Settings → Quick Connect. Once you’re signed in, return here and choose Finish.';
    show('Sign in to Seerr',bridge
      ? 'Seerr lets you request movies and shows. Choose Connect Seerr to check your account. If prompted, approve Quick Connect in Jellyfin, then return to the Seerr tab.'
      : manual);
    if(bridge) action('Connect Seerr ↗',connectSeerr,true);
    const open=action('Open Seerr ↗',s.seerr,!bridge);
    const qc=action('Jellyfin Quick Connect ↗',s.jellyfin+'/web/#/quickconnect');
    if(bridge){
      const fallback=document.createElement('details');
      const summary=document.createElement('summary');
      summary.textContent='Sign in manually';
      const hint=document.createElement('p');
      hint.textContent=manual;
      fallback.append(summary,hint,open,qc);
      controls.append(fallback);
    }
    if(s.televisions?.length){
      notice.textContent='Activity detected on '+s.televisions.join(', ')+'.';
      if(s.tvEnabled && !reviewing) action('Connect another TV',()=>request('tv-more'));
    }
    if(!reviewing && !s.guide) skip();
  }else{
    const skipped=['Passkey','Jellyfin','TV','Seerr'].filter((_,i)=>s.evidence[i]==='skipped');
    const recap=skipped.length?'You skipped '+skipped.join(', ')+'. ':'';
    show('Enjoy the show',recap+'Open Jellyfin to watch or Seerr to request a title. Choose Back to revisit any step.');
    if(s.televisions?.length) el('#body').textContent+='\n\nTV activity detected on '+s.televisions.join(', ');
    action('Watch on Jellyfin ↗',s.jellyfin,true);
    action('Request on Seerr ↗',s.seerr);
    action('Manage passkeys ↗',s.pocket);
  }
  const tip=[brand.signIn,brand.library,brand.tv,brand.requests][step];
  if(tip){
    const note=document.createElement('p');
    note.className='host-tip';
    note.textContent=tip;
    controls.prepend(note);
  }
  navigation(step);
  el('article').classList.toggle('complete',step===4);

  if(!sameStep){
    if(!matchMedia('(prefers-reduced-motion: reduce)').matches){
      el('article').animate?.([{transform:'translateY(5px)',opacity:.82},{transform:'none',opacity:1}],{duration:170,easing:'ease-out'});
    }
    el('h1').focus({preventScroll:true});
    window.scrollTo(0,0);
  }
}
function updateTV(){
  if(!el('#code').hasAttribute('aria-invalid')){
    notice.textContent=state.tvState==='approved'
      ? 'Approved in Jellyfin. Waiting for activity from '+state.tvLabel+'. You can also confirm the connection manually.'
      : 'Waiting for Quick Connect approval. Approve only your own TV in Jellyfin, then return here. If no tab opened, allow pop-ups and try again.';
  }
  schedule();
}
function schedule(){
  if(!state.tvState && Date.now()>=deadline){
    notice.textContent='Automatic checks paused. Continue below or check again manually.';
    return;
  }
  if(!document.hidden){
    timer=setTimeout(()=>request(state.tvState?'tv-check':'check'),3000);
  }
}
async function request(op){
  if(busy)return;
  checking=op==='check'||op==='tv-check'||op==='tv-start';
  busy=true;clearTimeout(timer);
  try{
    const url=op==='redeem'?'redeem':op?'advance':'status';
    let response=await api(url,!op?null:op==='redeem'?{token:invitation,allowGuide:true}:{step:state.step,action:op});
    if(!response)return;
    if(op==='redeem' && response.status===400){
      unavailable();
      return;
    }
    if(op==='redeem' && response.status===429){
      notice.textContent='Too many attempts. Wait a minute, then choose Continue setup.';
      return;
    }
    if(response.status===507){
      notice.textContent='There isn’t enough space to save setup. Ask your host to clear expired invitations, then try again.';
      return;
    }
    if(checking && response.status===502 && response.headers.get("X-Admitarr-Check")==="unavailable"){
      notice.textContent='We couldn’t check your passkey. Choose Next after you’ve saved it.';
      return;
    }
    if(op!=='redeem' && (response.status===429 || response.status>=500)){
      const after=response.headers.get('Retry-After');
      const delay=/^\d+$/.test(after)?Number(after)*1000:Date.parse(after)-Date.now()||0;
      recover(Math.min(delay,2147483647));return;
    }
    el('#retry')?.remove();
    recovering=false;
    if(op==='redeem' && response.ok){
      invitation=undefined;
      if(response.status===200){
        const {code,origin,remainingMs,guide,pocket,jellyfin,seerr}=await response.json();
        if(guide){
          draw({guide,pocket,jellyfin,seerr,step:0,evidence:[]});
          return;
        }
        enrollment=origin+'/lc/'+encodeURIComponent(code);
        enrollmentUntil=Date.now()+remainingMs;
        enrollmentTimer=setTimeout(()=>unavailable(),remainingMs);
      }
      controls.replaceChildren();
      setTimeout(()=>request(),0);return;
    }
    if(response.status===424){
      if(state.step===0){
        notice.textContent='We couldn’t check your passkey. Choose Next after you’ve saved it.';
        return;
      }
      if(state.step===2){
        state.tvState='';
        notice.textContent='We couldn’t check your TV. Choose “My TV is connected” if your library is open, or try a new code.';
        return;
      }
      if(state.step===3){
        notice.textContent='We couldn’t start another TV check. Open Quick Connect in Jellyfin to approve your TV manually.';
        return;
      }
      state.observe=false;
      notice.textContent='We couldn’t check your sign-in. Confirm below when your library opens.';
      return;
    }
    if(response.status===202){
      failures=0;
      if(op==='tv-check'){schedule();return;}
      notice.textContent=state.step===1?'Waiting for Jellyfin. Confirm below when your library opens.':'Waiting for a passkey. You can also choose Next.';
      schedule();return;
    }

    if(op && op!=='redeem' && (response.status===409||response.status===204)){
      // Reconcile before processing queued navigation. A successful check
      // already advances the server step, so never replay Next on the new step.
      response=await api('status');
      if(!response)return;
    }
    if(!response.ok)throw Error();
    if(op) failures=0;
    const saved=await response.json();
    const back=queued?.delta===-1 && queued.step===viewed;
    if(back) queued=undefined;
    // A background status change must not replace an active TV input.
    // Keep the code and focus in the DOM, never copy the value into state.
    if(!back && viewed===2 && state?.step===2 && saved.step===2 && saved.tvState &&
       saved.inviteID===state.inviteID && state.tvEnabled===saved.tvEnabled){
      state=saved;
      updateTV();
      return;
    }
    draw(saved,back?Math.min(viewed-1,saved.step):saved.step);
  }catch{
    if(op==='redeem' && invitation){
      notice.textContent='We couldn’t confirm whether setup started. Try Resume setup first. If that fails, reopen your invitation.';
      if(!el('#resume')) action('Resume setup',()=>request()).id='resume';
    }else recover(0);
  }finally{
    checking=busy=false;
    const pending=queued;
    queued=undefined;
    if(pending && state && pending.step===viewed) navigate(pending.delta,pending.skip);
  }
}
document.addEventListener('visibilitychange',()=>{
  if(document.hidden)clearTimeout(timer);
  else if(recovering) resumeRecovery();
  else if(viewed!==state?.step || state?.guide) return;
  else if(state?.tvState) request('tv-check');
  else if((state?.step===0&&state.check)||state?.observe) request('check');
});
window.addEventListener('online',()=>{if(recovering) resumeRecovery();});
// On a history restore, check that this tab still owns its setup session.
window.addEventListener('pageshow', event=>{
  if(event.persisted && state && !state.guide) request();
});
async function openInvitation(){
  // An already-accepted URL can resume only its own authenticated session.
  // Never send the fragment on a status check or redeem on page load.
  if(inviteID==='invalid'||!invitation.includes('.')){
    invitation=undefined;
    show('Check your invitation link','Open the complete link your host sent you, including everything after the # sign.');
    return;
  }
  if(inviteID){
    controls.replaceChildren();
    notice.textContent='Checking for your setup…';
    try{
      const response=await api('status',null,true);
      if(response.ok){
        const current=await response.json();
        if(current.inviteID===inviteID){
          invitation=undefined;
          draw(current);
          return;
        }
      }
    }catch{
      // Keep the original link usable if the optional check is unavailable.
    }
    notice.textContent='';
  }
  const intro=document.createElement('p');
  intro.className='intro';
  intro.textContent='First you’ll sign in with '+provider+'. Then you’ll open Jellyfin. Keep this tab open so you can come back.';
  controls.append(intro);
  action('Continue setup',()=>request('redeem'),true);
  const hint=document.createElement('p');
  hint.className='hint';
  hint.textContent='Opened this in a messaging app? Before continuing, open the original link in your usual browser. Use that browser to save your place.';
  controls.append(hint);
}
// Keep the popup handle and challenge in memory only. The helper never posts
// Seerr cookies, Quick Connect secrets or the complete /auth/me response.
let seerrWindow, seerrNonce, seerrTimer, seerrDeadline;
function resetSeerr(cancel=true){
  if(cancel && seerrWindow && !seerrWindow.closed && seerrNonce){
    seerrWindow.postMessage({type:'seerr-cancel',nonce:seerrNonce},state.seerr);
  }
  clearTimeout(seerrTimer);
  seerrWindow = seerrNonce = undefined;
}
function seerrInterrupted(){
  resetSeerr();
  notice.textContent='Seerr setup didn’t finish. Choose Connect Seerr to try again or Sign in manually.';
}
function watchSeerr(){
  clearTimeout(seerrTimer);
  if(!seerrWindow) return;
  if(seerrWindow.closed || Date.now()>=seerrDeadline) return seerrInterrupted();
  seerrTimer=setTimeout(watchSeerr,1000);
}
window.addEventListener('focus',watchSeerr);
function connectSeerr(){
  if(busy) return;
  resetSeerr();
  seerrWindow=window.open(state.seerr+'/onboard/','_blank');
  if(!seerrWindow){
    notice.textContent='Your browser blocked the new tab. Allow pop-ups for this site or choose Sign in manually.';
    return;
  }
  notice.textContent='Continue in the Seerr tab. Keep this page open.';
  seerrDeadline=Date.now()+15000;
  watchSeerr();
}
window.addEventListener('message',async event=>{
  if(!state?.seerrBridge || !seerrWindow || event.source!==seerrWindow || event.origin!==state.seerr || busy) return;
  const data=event.data;
  const popup=seerrWindow;
  if(data?.type==='seerr-ready' && !seerrNonce){
    busy=true;
    try{
      const response=await api('seerr',{action:'start'});
      if(!response)return;
      if(!response.ok) throw Error();
      const {nonce}=await response.json();
      if(popup!==seerrWindow) return;
      seerrNonce=nonce;
      // The server challenge lasts five minutes, even if this tab sleeps.
      seerrDeadline=Date.now()+300000;
      popup.postMessage({type:'seerr-start',nonce},state.seerr);
    }catch{
      resetSeerr();
      notice.textContent='Couldn’t connect to Seerr. Try again or choose Sign in manually.';
    }finally{busy=false;}
    return;
  }
  if(!seerrNonce||data?.nonce!==seerrNonce) return;
  if(data.type==='seerr-ended') return seerrInterrupted();
  if(data.type!=='seerr-result') return;
  const nonce=seerrNonce;
  resetSeerr(false);
  busy=true;
  try{
    const response=await api('seerr',{action:'finish',report:{nonce,jellyfinID:data.jellyfinID,seerrID:data.seerrID}});
    if(!response)return;
    popup.postMessage({type:'seerr-ack',nonce,status:response.status},state.seerr);
    if(response.status===204) setTimeout(()=>request(),0);
    else if(response.status===422) notice.textContent='Different Seerr account detected. Switch accounts in Seerr and try again.';
    else throw Error();
  }catch{
    notice.textContent='We couldn’t confirm your Seerr account. Try again or choose Finish.';
  }finally{busy=false;}
});

if(invitation) openInvitation();
else request();
