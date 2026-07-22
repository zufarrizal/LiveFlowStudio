const storedEvents = [
  {id:'ev-01', name:'Give 1 Diamond', trigger:'Specific gift · Rose', image:'assets/gifts/1_Rose.webp'},
  {id:'ev-02', name:'Spawn TNT', trigger:'Specific gift · Rosa', image:'assets/gifts/10_Rosa.webp'},
  {id:'ev-03', name:'Freeze Player', trigger:'Minimum gift · 6 coins', image:'assets/gifts/6_Divine Fingers.webp'},
  {id:'ev-04', name:'Give Diamonds', trigger:'Minimum gift · 100 coins', image:'assets/gifts/100_Bouquet.webp'},
  {id:'ev-05', name:'Welcome Viewer', trigger:'Join', icon:'fa-user-plus', glyph:'\uf234'},
  {id:'ev-06', name:'First Activity Bonus', trigger:'First user activity', icon:'fa-bolt', glyph:'\uf0e7'},
  {id:'ev-07', name:'Share Reward', trigger:'Share', icon:'fa-share-nodes', glyph:'\uf1e0'},
  {id:'ev-08', name:'Spawn Friendly Wolf', trigger:'Follow', icon:'fa-user-check', glyph:'\uf4fc'},
  {id:'ev-09', name:'Subscriber Power Up', trigger:'Subscribe', icon:'fa-star', glyph:'\uf005'},
  {id:'ev-10', name:'Like Milestone', trigger:'Sending likes · 100 taps', icon:'fa-heart', glyph:'\uf004'},
  {id:'ev-11', name:'Read Chat Message', trigger:'Chat · any comment', icon:'fa-comment', glyph:'\uf075'},
  {id:'ev-12', name:'Heal Player', trigger:'Comment command · !heal', icon:'fa-terminal', glyph:'\uf120'},
  {id:'ev-13', name:'Weather Clear', trigger:'Comment command · !sun', icon:'fa-cloud-sun', glyph:'\uf6c4'},
  {id:'ev-14', name:'Cheer Mode', trigger:'Specific gift · Cheer You Up', image:'assets/gifts/9_Cheer You Up.webp'},
  {id:'ev-15', name:'Speed Boost', trigger:'Specific gift · Perfume', image:'assets/gifts/20_Perfume.webp'},
  {id:'ev-16', name:'Random Item', trigger:'Specific gift · Doughnut', image:'assets/gifts/30_Doughnut.webp'},
  {id:'ev-17', name:'Lightning Strike', trigger:'Specific gift · Single Strike', image:'assets/gifts/70_Single Strike.webp'},
  {id:'ev-18', name:'Spawn Cat', trigger:'Specific gift · Cat', image:'assets/gifts/222_Cat.webp'},
  {id:'ev-19', name:'Fan Club Welcome', trigger:'Fan club join', icon:'fa-people-group', glyph:'\ue533'},
  {id:'ev-20', name:'Subscriber Emote Alert', trigger:'Subscriber emote', icon:'fa-face-smile', glyph:'\uf118'},
].map((event, index) => ({...event, visible:index < 16}));

const rowsPerPage = 4;
let events = [];
let currentPage = 0;
let toastTimer;
const byId = (id) => document.getElementById(id);
const elements = {
  total:byId('eventTotal'), search:byId('eventSearch'), showAll:byId('showAllEvents'), hideAll:byId('hideAllEvents'),
  queue:byId('eventQueue'), grid:byId('eventGrid'), empty:byId('emptyPreview'), perRow:byId('itemsPerRow'),
  previous:byId('previousPage'), next:byId('nextPage'), pageLabel:byId('pageLabel'), pageRange:byId('pageRange'),
  reset:byId('resetDemo'), export:byId('exportPng'), darkExport:byId('darkExport'), toast:byId('toast'),
};

function cloneDefaults(){ return storedEvents.map((event) => ({...event})); }
function normalized(value){ return String(value || '').normalize('NFKD').replace(/[\u0300-\u036f]/g,'').toLowerCase().trim(); }
function visibleEvents(){ return events.filter((event) => event.visible); }
function getColumns(){ return Number(elements.perRow.value) || 5; }
function getPageSize(){ return getColumns() * rowsPerPage; }
function getPageCount(){ return Math.max(1, Math.ceil(visibleEvents().length / getPageSize())); }
function getPageEvents(){ const start=currentPage*getPageSize(); return visibleEvents().slice(start,start+getPageSize()); }

function showToast(message){
  clearTimeout(toastTimer); elements.toast.textContent=message; elements.toast.classList.add('show');
  toastTimer=setTimeout(() => elements.toast.classList.remove('show'),3000);
}

function eventVisual(event, className){
  const frame=document.createElement('span'); frame.className=className;
  if(event.image){ const image=document.createElement('img'); image.src=event.image; image.alt=''; frame.appendChild(image); }
  else { const icon=document.createElement('i'); icon.className=`fa-solid ${event.icon}`; icon.setAttribute('aria-hidden','true'); frame.appendChild(icon); }
  return frame;
}

function setVisibility(eventId, visible){
  const event=events.find((item) => item.id===eventId); if(!event) return;
  event.visible=visible; currentPage=Math.min(currentPage,getPageCount()-1); renderAll();
  showToast(`${event.name} ${visible ? 'is now visible' : 'is now hidden'}.`);
}

function renderQueue(){
  const query=normalized(elements.search.value);
  const matches=events.filter((event) => !query || normalized(`${event.name} ${event.trigger}`).includes(query));
  elements.queue.replaceChildren();
  elements.total.textContent=`${visibleEvents().length} / ${events.length}`;
  if(!matches.length){ const empty=document.createElement('div'); empty.className='gift-empty'; empty.textContent='Event tidak ditemukan.'; elements.queue.appendChild(empty); return; }
  matches.forEach((event) => {
    const row=document.createElement('label'); row.className='queue-item event-choice'; row.classList.toggle('is-hidden',!event.visible);
    const visual=eventVisual(event,'queue-gift');
    const copy=document.createElement('span'); copy.className='queue-copy';
    const title=document.createElement('strong'); title.textContent=event.name;
    const meta=document.createElement('small'); meta.textContent=event.trigger; copy.append(title,meta);
    const toggle=document.createElement('input'); toggle.type='checkbox'; toggle.checked=event.visible; toggle.setAttribute('aria-label',`Show ${event.name}`);
    const switchTrack=document.createElement('span'); switchTrack.className='switch-track';
    toggle.addEventListener('change',() => setVisibility(event.id,toggle.checked));
    row.append(visual,copy,toggle,switchTrack); elements.queue.appendChild(row);
  });
}

function renderPreview(){
  const shown=visibleEvents(); const pageCount=getPageCount(); currentPage=Math.min(currentPage,pageCount-1);
  const pageEvents=getPageEvents(); const start=currentPage*getPageSize();
  elements.grid.style.setProperty('--columns',String(getColumns())); elements.grid.replaceChildren();
  pageEvents.forEach((event,index) => {
    const card=document.createElement('article'); card.className='event-card'; card.style.animationDelay=`${index*12}ms`; card.title=`${event.name} · ${event.trigger}`;
    card.append(eventVisual(event,'gift-frame'));
    const caption=document.createElement('div'); caption.className='event-caption'; caption.textContent=event.name; card.append(caption); elements.grid.appendChild(card);
  });
  elements.empty.hidden=shown.length>0; elements.previous.disabled=currentPage===0; elements.next.disabled=currentPage>=pageCount-1;
  elements.pageLabel.textContent=`Page ${currentPage+1} / ${pageCount}`;
  elements.pageRange.textContent=pageEvents.length ? `Events ${start+1}–${start+pageEvents.length} of ${shown.length}` : '0 events';
}

function renderAll(){ renderQueue(); renderPreview(); }
function roundedRect(ctx,x,y,width,height,radius){ const r=Math.min(radius,width/2,height/2); ctx.beginPath(); ctx.moveTo(x+r,y); ctx.arcTo(x+width,y,x+width,y+height,r); ctx.arcTo(x+width,y+height,x,y+height,r); ctx.arcTo(x,y+height,x,y,r); ctx.arcTo(x,y,x+width,y,r); ctx.closePath(); }
function loadImage(source){ return new Promise((resolve,reject) => { const image=new Image(); image.onload=()=>resolve(image); image.onerror=reject; image.src=source; }); }
function wrapText(ctx,text,maxWidth){
  const words=String(text).split(/\s+/).filter(Boolean); if(!words.length) return [''];
  const fullText=words.join(' '); if(ctx.measureText(fullText).width<=maxWidth) return [fullText];
  let balanced=null;
  for(let split=1;split<words.length;split+=1){
    const first=words.slice(0,split).join(' '),second=words.slice(split).join(' ');
    const firstWidth=ctx.measureText(first).width,secondWidth=ctx.measureText(second).width;
    if(firstWidth<=maxWidth&&secondWidth<=maxWidth){
      const score=Math.abs(firstWidth-secondWidth);
      if(!balanced||score<balanced.score) balanced={lines:[first,second],score};
    }
  }
  if(balanced) return balanced.lines;
  const firstLine=words[0];
  return [firstLine,`${words.slice(1).join(' ').slice(0,22)}…`];
}

async function exportPage(){
  const pageEvents=getPageEvents(); if(!pageEvents.length){ showToast('Enable at least one event before downloading a PNG.'); return; }
  elements.export.disabled=true; elements.export.textContent='Creating PNG...';
  try{
    await document.fonts.ready;
    const width=1920,height=1080,canvas=document.createElement('canvas'); canvas.width=width; canvas.height=height; const ctx=canvas.getContext('2d');
    if(elements.darkExport.checked){ ctx.fillStyle='#171b1f'; ctx.fillRect(0,0,width,height); }
    const columns=getColumns(),padX=70,padY=55,gapX=24,gapY=22;
    const cellWidth=(width-padX*2-gapX*(columns-1))/columns,cellHeight=(height-padY*2-gapY*(rowsPerPage-1))/rowsPerPage;
    const fontSize=({4:36,5:34,6:28,7:26,8:23})[columns]||32,imageLimit=({4:150,5:138,6:126,7:114,8:104})[columns]||130;
    ctx.textAlign='center'; ctx.textBaseline='middle';
    for(let index=0;index<pageEvents.length;index+=1){
      const event=pageEvents[index],column=index%columns,row=Math.floor(index/columns),cellX=padX+column*(cellWidth+gapX),cellY=padY+row*(cellHeight+gapY);
      const imageSize=Math.min(cellWidth*.48,cellHeight*.57,imageLimit),imageX=cellX+(cellWidth-imageSize)/2,imageY=cellY+2;
      roundedRect(ctx,imageX,imageY,imageSize,imageSize,20); ctx.fillStyle='rgba(15,23,30,.94)'; ctx.fill(); ctx.lineWidth=4; ctx.strokeStyle='rgba(8,15,21,.98)'; ctx.stroke();
      if(event.image){ const source=await loadImage(event.image),inset=14,ratio=Math.min((imageSize-inset*2)/source.width,(imageSize-inset*2)/source.height); const drawWidth=source.width*ratio,drawHeight=source.height*ratio; ctx.drawImage(source,imageX+(imageSize-drawWidth)/2,imageY+(imageSize-drawHeight)/2,drawWidth,drawHeight); }
      else { ctx.fillStyle='#38bce5'; ctx.font=`900 ${Math.round(imageSize*.45)}px "Font Awesome 6 Free"`; ctx.fillText(event.glyph,imageX+imageSize/2,imageY+imageSize/2); }
      const captionHeight=90,captionWidth=cellWidth*.9,captionX=cellX+(cellWidth-captionWidth)/2,captionY=imageY+imageSize+14;
      roundedRect(ctx,captionX,captionY,captionWidth,captionHeight,20); ctx.fillStyle='rgba(15,23,30,.94)'; ctx.fill(); ctx.lineWidth=4; ctx.strokeStyle='rgba(8,15,21,.98)'; ctx.stroke();
      ctx.fillStyle='#fff'; ctx.font=`400 ${fontSize}px "Luckiest Guy", "Arial Black", sans-serif`; const lines=wrapText(ctx,event.name,captionWidth-34),lineHeight=fontSize,firstY=captionY+captionHeight/2-((lines.length-1)*lineHeight)/2+2;
      lines.forEach((line,lineIndex)=>ctx.fillText(line,cellX+cellWidth/2,firstY+lineIndex*lineHeight,captionWidth-34));
    }
    const blob=await new Promise((resolve)=>canvas.toBlob(resolve,'image/png')),url=URL.createObjectURL(blob),link=document.createElement('a'); link.href=url; link.download=`liveflow-event-list-box-page-${String(currentPage+1).padStart(2,'0')}.png`; document.body.appendChild(link); link.click(); link.remove(); setTimeout(()=>URL.revokeObjectURL(url),1000); showToast(`PNG for page ${currentPage+1} is ready.`);
  }catch(error){ console.error(error); showToast('Could not create the PNG. Run the demo through run-demo.bat.'); }
  finally{ elements.export.disabled=false; elements.export.textContent='Download PNG'; }
}

elements.search.addEventListener('input',renderQueue);
elements.showAll.addEventListener('click',()=>{ events.forEach((event)=>event.visible=true); currentPage=0; renderAll(); showToast('All events are now visible.'); });
elements.hideAll.addEventListener('click',()=>{ events.forEach((event)=>event.visible=false); currentPage=0; renderAll(); showToast('All events are now hidden.'); });
elements.perRow.addEventListener('change',()=>{ currentPage=0; renderPreview(); });
elements.previous.addEventListener('click',()=>{ if(currentPage>0){ currentPage-=1; renderPreview(); } });
elements.next.addEventListener('click',()=>{ if(currentPage<getPageCount()-1){ currentPage+=1; renderPreview(); } });
elements.reset.addEventListener('click',()=>{ events=cloneDefaults(); elements.search.value=''; currentPage=0; renderAll(); showToast('The demo has been reset.'); });
elements.export.addEventListener('click',exportPage);
events=cloneDefaults(); renderAll();
