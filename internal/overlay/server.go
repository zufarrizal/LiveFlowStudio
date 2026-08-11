package overlay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"LiveFlowStudio/internal/domain"
	"github.com/gorilla/websocket"
)

const widgetHTML = `<!doctype html>
<html>
<head>
<meta charset="utf-8">
<style>
html,body{margin:0;width:100%;height:100%;overflow:hidden;background:transparent;font-family:Arial,sans-serif}
#stage{position:relative;width:100%;height:100%;color:#fff;text-align:center}
.overlay-layer{position:absolute;inset:0;display:flex;align-items:center;justify-content:center}
.media-layer{z-index:10}
.media-layer img,.media-layer video{max-width:100%;max-height:100%;object-fit:contain}
.media-layer iframe{width:100%;height:100%;border:0}
.alert-layer{z-index:20;pointer-events:none}
.card{padding:24px 32px;border-radius:18px;background:rgba(15,15,18,.78);font-size:42px;text-shadow:0 3px 12px #000;white-space:pre-wrap}
.animation-layer{z-index:30;pointer-events:none;overflow:hidden}
.animation-symbol{position:absolute;top:-12%;font-size:44px;animation:fall linear infinite;text-shadow:0 3px 10px rgba(0,0,0,.45)}
@keyframes fall{0%{transform:translateY(-15vh) rotate(0deg);opacity:0}10%{opacity:1}100%{transform:translateY(125vh) rotate(720deg);opacity:0}}
</style>
</head>
<body><div id="stage"></div><script>
const p=new URLSearchParams(location.search),stage=document.getElementById('stage');
const overlayEffects=new Set(['animation','picture','video','youtube','alert']);
const wsProtocol=location.protocol==='https:'?'wss:':'ws:';
const ws=new WebSocket(wsProtocol+'//'+location.host+'/ws?screen='+encodeURIComponent(p.get('screen')));
let youtubePlayer=null,youtubeGeneration=0,youtubeAPIPromise;

function clear(){
  youtubeGeneration++;
  if(youtubePlayer){try{youtubePlayer.destroy()}catch{}youtubePlayer=null}
  stage.replaceChildren();
}
function hasEffect(job,effect){return overlayEffects.has(effect)&&Array.isArray(job.effects)&&job.effects.includes(effect)}
function layer(className){const el=document.createElement('div');el.className='overlay-layer '+className;stage.append(el);return el}
function replaceTokens(value,context){return String(value||'').replace(/\{([a-zA-Z0-9_]+)\}/g,(_,key)=>context&&context[key]!=null?context[key]:'')}
function youtubeVideoID(value){
  if(!value)return '';
  try{
    const parsed=new URL(String(value));
    const host=parsed.hostname.toLowerCase().replace(/^www\./,'');
    let id='';
    if(host==='youtu.be')id=parsed.pathname.split('/').filter(Boolean)[0]||'';
    if(host==='youtube.com'||host==='m.youtube.com')id=parsed.searchParams.get('v')||parsed.pathname.match(/^\/(?:embed|shorts)\/([^/?]+)/)?.[1]||'';
    return /^[a-zA-Z0-9_-]{6,20}$/.test(id)?id:'';
  }catch{return ''}
}
function mutedYouTubeEmbed(id){return id?'https://www.youtube-nocookie.com/embed/'+encodeURIComponent(id)+'?autoplay=1&mute=1&playsinline=1&controls=0&rel=0':''}
function audibleYouTubeEmbed(id){return id?'https://www.youtube-nocookie.com/embed/'+encodeURIComponent(id)+'?autoplay=1&playsinline=1&controls=0&rel=0&enablejsapi=1&origin='+encodeURIComponent(location.origin):''}
function loadYouTubeAPI(){
  if(window.YT&&window.YT.Player)return Promise.resolve(window.YT);
  if(youtubeAPIPromise)return youtubeAPIPromise;
  youtubeAPIPromise=new Promise((resolve,reject)=>{
    const previousReady=window.onYouTubeIframeAPIReady;
    const timeout=setTimeout(()=>reject(new Error('YouTube IFrame API timed out')),5000);
    window.onYouTubeIframeAPIReady=()=>{
      clearTimeout(timeout);
      if(previousReady)previousReady();
      window.YT&&window.YT.Player?resolve(window.YT):reject(new Error('YouTube IFrame API did not initialize'));
    };
    const script=document.createElement('script');
    script.src='https://www.youtube.com/iframe_api';
    script.async=true;
    script.onerror=()=>{clearTimeout(timeout);reject(new Error('YouTube IFrame API failed to load'))};
    document.head.append(script);
  });
  return youtubeAPIPromise;
}
function retryYouTubeMuted(player){
  player.mute();
  player.playVideo();
  console.warn('YouTube autoplay with sound was blocked; playback continued muted.');
}
function playYouTube(value,volume){
  const id=youtubeVideoID(value);
  if(!id)return;
  const generation=youtubeGeneration,target=layer('media-layer youtube-layer'),frame=document.createElement('iframe');
  frame.src=audibleYouTubeEmbed(id);
  frame.allow='autoplay; encrypted-media; picture-in-picture';
  frame.referrerPolicy='strict-origin-when-cross-origin';
  frame.allowFullscreen=true;
  target.append(frame);
  let fallbackAttempted=false;
  loadYouTubeAPI().then((api)=>{
    if(generation!==youtubeGeneration||!frame.isConnected)return;
    youtubePlayer=new api.Player(frame,{
      events:{
        onReady:(event)=>{event.target.setVolume(Math.max(0,Math.min(100,Number(volume??100))));event.target.playVideo()},
        onAutoplayBlocked:(event)=>{if(fallbackAttempted)return;fallbackAttempted=true;retryYouTubeMuted(event.target)}
      }
    });
  }).catch((error)=>{
    if(generation!==youtubeGeneration||!frame.isConnected)return;
    console.warn('YouTube API unavailable; using muted autoplay iframe.',error);
    frame.src=mutedYouTubeEmbed(id);
  });
}
function renderAnimation(name){
  if(!name)return;
  const target=layer('animation-layer');
  const normalized=String(name).toLowerCase();
  const symbols=normalized.includes('heart')?['❤','💖','💕']:normalized.includes('firework')?['✨','🎆','🎇']:['🎉','◆','●','■'];
  for(let index=0;index<32;index+=1){
    const symbol=document.createElement('span');
    symbol.className='animation-symbol';
    symbol.textContent=symbols[index%symbols.length];
    symbol.style.left=((index*37)%101)+'%';
    symbol.style.animationDelay=(-(index%9)*.37)+'s';
    symbol.style.animationDuration=(2.8+(index%7)*.24)+'s';
    target.append(symbol);
  }
}
function renderJob(job){
  const settings=job.settings||{};
  clear();

  if(hasEffect(job,'picture')&&(settings.pictureAsset||settings.picture)){
    const image=document.createElement('img');
    image.src=settings.pictureAsset?'/media/picture/'+encodeURIComponent(settings.pictureAsset):settings.picture;
    layer('media-layer picture-layer').append(image);
  }

  if(hasEffect(job,'video')&&(settings.videoAsset||settings.video)){
    const video=document.createElement('video');
    video.src=settings.videoAsset?'/media/video/'+encodeURIComponent(settings.videoAsset):settings.video;
    video.autoplay=true;
    video.playsInline=true;
    video.volume=Math.max(0,Math.min(1,Number(job.volume??100)/100));
    layer('media-layer video-layer').append(video);
    video.play().catch((error)=>console.error('Video playback failed',error));
  }

  if(hasEffect(job,'youtube')){
    playYouTube(settings.youtube,job.volume);
  }

  if(hasEffect(job,'animation'))renderAnimation(settings.animation);

  if(hasEffect(job,'alert')&&String(settings.alertText||'').trim()){
    const card=document.createElement('div');
    card.className='card';
    card.textContent=replaceTokens(settings.alertText,job.context||{});
    if(settings.alertColor)card.style.color=settings.alertColor;
    layer('alert-layer').append(card);
  }
}
ws.onmessage=(message)=>{
  const payload=JSON.parse(message.data);
  if(payload.type==='complete'){clear();return}
  if(payload.type==='job')renderJob(payload.job);
};
</script></body></html>`

type screenState struct {
	mu         sync.Mutex
	queueLimit int
	queue      []domain.ExecutionJob
	clients    map[*websocket.Conn]struct{}
	changed    chan struct{}
	playing    bool
	generation uint64
}

type Server struct {
	address          string
	audioDirectory   string
	pictureDirectory string
	videoDirectory   string
	giftDirectory    string
	server           *http.Server
	listener         net.Listener
	screens          map[int]*screenState
	ctx              context.Context
	cancel           context.CancelFunc
	onStatus         func(domain.OverlayScreen)
	onJob            func(domain.ExecutionJob, string)
	mu               sync.Mutex
}

func New(address string, initial []domain.OverlayScreen, onStatus func(domain.OverlayScreen), onJob func(domain.ExecutionJob, string)) (*Server, error) {
	return NewConfigured(address, initial, onStatus, onJob)
}

func NewConfigured(address string, initial []domain.OverlayScreen, onStatus func(domain.OverlayScreen), onJob func(domain.ExecutionJob, string)) (*Server, error) {
	if address == "" {
		address = "127.0.0.1:18080"
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{address: address, screens: make(map[int]*screenState, 8), ctx: ctx, cancel: cancel, onStatus: onStatus, onJob: onJob}
	limits := map[int]int{}
	for _, screen := range initial {
		limits[screen.ID] = screen.QueueLimit
	}
	for id := 1; id <= 8; id++ {
		limit, ok := limits[id]
		if !ok {
			limit = 5
		}
		s.screens[id] = &screenState{queueLimit: limit, clients: make(map[*websocket.Conn]struct{}), changed: make(chan struct{})}
	}
	return s, nil
}

func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server != nil {
		return nil
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/widget/myactions", s.handleWidget)
	mux.HandleFunc("/media/audio/", s.handleAudio)
	mux.HandleFunc("/media/picture/", s.handlePicture)
	mux.HandleFunc("/media/video/", s.handleVideo)
	mux.HandleFunc("/media/gift/", s.handleGift)
	mux.HandleFunc("/ws", s.handleWebSocket)
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return err
	}
	s.listener = listener
	s.address = listener.Addr().String()
	server := &http.Server{Handler: securityHeaders(mux), ReadHeaderTimeout: 5 * time.Second}
	s.server = server
	go func() { _ = server.Serve(listener) }()
	return nil
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) Close(ctx context.Context) error {
	s.cancel()
	s.mu.Lock()
	server := s.server
	s.server = nil
	s.mu.Unlock()
	for _, screen := range s.screens {
		screen.mu.Lock()
		for client := range screen.clients {
			_ = client.Close()
		}
		screen.clients = make(map[*websocket.Conn]struct{})
		screen.queue = nil
		screen.mu.Unlock()
	}
	if server != nil {
		return server.Shutdown(ctx)
	}
	return nil
}
func (s *Server) Address() string { return s.address }
func (s *Server) URL(screen int) string {
	return fmt.Sprintf("http://%s/widget/myactions?screen=%d", s.address, screen)
}

func (s *Server) SetAudioDirectory(directory string) {
	s.mu.Lock()
	s.audioDirectory = filepath.Clean(strings.TrimSpace(directory))
	s.mu.Unlock()
}

func (s *Server) SetPictureDirectory(directory string) {
	s.mu.Lock()
	s.pictureDirectory = filepath.Clean(strings.TrimSpace(directory))
	s.mu.Unlock()
}

func (s *Server) SetVideoDirectory(directory string) {
	s.mu.Lock()
	s.videoDirectory = filepath.Clean(strings.TrimSpace(directory))
	s.mu.Unlock()
}

func (s *Server) SetGiftDirectory(directory string) {
	s.mu.Lock()
	s.giftDirectory = filepath.Clean(strings.TrimSpace(directory))
	s.mu.Unlock()
}

func (s *Server) handleAudio(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/media/audio/")
	if name == "" || name != filepath.Base(name) {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".mp3" && ext != ".wav" && ext != ".ogg" && ext != ".m4a" {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	directory := s.audioDirectory
	s.mu.Unlock()
	if directory == "" {
		http.NotFound(w, r)
		return
	}
	filePath := filepath.Join(directory, name)
	info, err := os.Stat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filePath)
}

func (s *Server) handlePicture(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/media/picture/")
	if name == "" || name != filepath.Base(name) {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".png" && ext != ".jpg" && ext != ".jpeg" && ext != ".gif" && ext != ".webp" {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	directory := s.pictureDirectory
	s.mu.Unlock()
	if directory == "" {
		http.NotFound(w, r)
		return
	}
	filePath := filepath.Join(directory, name)
	info, err := os.Stat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filePath)
}

func (s *Server) handleVideo(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/media/video/")
	if name == "" || name != filepath.Base(name) {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".mp4" && ext != ".webm" && ext != ".ogv" && ext != ".m4v" {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	directory := s.videoDirectory
	s.mu.Unlock()
	if directory == "" {
		http.NotFound(w, r)
		return
	}
	filePath := filepath.Join(directory, name)
	info, err := os.Stat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filePath)
}

func (s *Server) handleGift(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/media/gift/")
	if name == "" || name != filepath.Base(name) {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".png" && ext != ".jpg" && ext != ".gif" && ext != ".webp" {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	directory := s.giftDirectory
	s.mu.Unlock()
	if directory == "" {
		http.NotFound(w, r)
		return
	}
	filePath := filepath.Join(directory, name)
	info, err := os.Stat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, filePath)
}

func (s *Server) validRequest(r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.URL.Query().Get("screen"))
	if err != nil || id < 1 || id > 8 {
		return 0, false
	}
	return id, true
}
func (s *Server) handleWidget(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.validRequest(r); !ok {
		http.Error(w, "invalid overlay screen", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(widgetHTML))
}

var upgrader = websocket.Upgrader{ReadBufferSize: 4096, WriteBufferSize: 4096, CheckOrigin: func(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	return err == nil && parsed.Host != "" && strings.EqualFold(parsed.Host, r.Host)
}}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	id, ok := s.validRequest(r)
	if !ok {
		http.Error(w, "invalid overlay screen", http.StatusBadRequest)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	screen := s.screens[id]
	screen.mu.Lock()
	screen.clients[conn] = struct{}{}
	shouldStart := !screen.playing && len(screen.queue) > 0
	screen.mu.Unlock()
	s.emitStatus(id)
	if shouldStart {
		go s.process(id)
	}
	defer func() {
		screen.mu.Lock()
		delete(screen.clients, conn)
		screen.mu.Unlock()
		_ = conn.Close()
		s.emitStatus(id)
	}()
	conn.SetReadLimit(2048)
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (s *Server) SetQueueLimit(id, limit int) error {
	if id < 1 || id > 8 {
		return errors.New("invalid screen")
	}
	if limit < 0 || limit > 1000 {
		return errors.New("queue limit must be between 0 and 1000")
	}
	screen := s.screens[id]
	screen.mu.Lock()
	screen.queueLimit = limit
	if len(screen.queue) > limit && limit > 0 {
		screen.queue = screen.queue[:limit]
	}
	signalScreenChangedLocked(screen)
	screen.mu.Unlock()
	s.emitStatus(id)
	return nil
}

func (s *Server) Enqueue(job domain.ExecutionJob) error {
	if job.Screen < 1 || job.Screen > 8 {
		return errors.New("invalid overlay screen")
	}
	screen := s.screens[job.Screen]
	screen.mu.Lock()
	if screen.queueLimit == 0 && (screen.playing || len(screen.queue) > 0) {
		screen.mu.Unlock()
		return errors.New("overlay screen is busy")
	}
	if screen.queueLimit > 0 && len(screen.queue) >= screen.queueLimit {
		screen.mu.Unlock()
		return errors.New("overlay queue is full")
	}
	screen.queue = append(screen.queue, job)
	shouldStart := !screen.playing && len(screen.clients) > 0
	screen.mu.Unlock()
	s.emitStatus(job.Screen)
	if shouldStart {
		go s.process(job.Screen)
	}
	return nil
}

// EnqueueContext waits for queue capacity instead of dropping an accepted
// Action burst. Session changes and application shutdown cancel the wait.
func (s *Server) EnqueueContext(ctx context.Context, job domain.ExecutionJob) error {
	if job.Screen < 1 || job.Screen > 8 {
		return errors.New("invalid overlay screen")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	screen := s.screens[job.Screen]
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if s.ctx.Err() != nil {
			return context.Canceled
		}
		screen.mu.Lock()
		busy := screen.queueLimit == 0 && (screen.playing || len(screen.queue) > 0)
		full := screen.queueLimit > 0 && len(screen.queue) >= screen.queueLimit
		if !busy && !full {
			screen.queue = append(screen.queue, job)
			shouldStart := !screen.playing && len(screen.clients) > 0
			screen.mu.Unlock()
			s.emitStatus(job.Screen)
			if shouldStart {
				go s.process(job.Screen)
			}
			return nil
		}
		changed := screen.changed
		screen.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.ctx.Done():
			return context.Canceled
		case <-changed:
		}
	}
}

// ClearAll removes queued jobs and immediately clears any visual that belongs
// to the previous TikTok LIVE room. A generation change prevents an older job
// timer from completing over a newer room's playback state.
func (s *Server) ClearAll() {
	for id := 1; id <= 8; id++ {
		screen := s.screens[id]
		screen.mu.Lock()
		screen.queue = nil
		screen.playing = false
		screen.generation++
		signalScreenChangedLocked(screen)
		clients := make([]*websocket.Conn, 0, len(screen.clients))
		for client := range screen.clients {
			clients = append(clients, client)
		}
		screen.mu.Unlock()
		s.broadcast(clients, map[string]interface{}{"type": "complete"})
		s.emitStatus(id)
	}
}

func (s *Server) process(id int) {
	screen := s.screens[id]
	for {
		screen.mu.Lock()
		if screen.playing || len(screen.queue) == 0 || len(screen.clients) == 0 {
			screen.mu.Unlock()
			return
		}
		job := screen.queue[0]
		screen.queue = screen.queue[1:]
		screen.playing = true
		signalScreenChangedLocked(screen)
		generation := screen.generation
		clients := make([]*websocket.Conn, 0, len(screen.clients))
		for client := range screen.clients {
			clients = append(clients, client)
		}
		screen.mu.Unlock()
		s.emitStatus(id)
		s.broadcast(clients, map[string]interface{}{"type": "job", "job": job})
		if s.onJob != nil {
			s.onJob(job, "started")
		}
		duration := time.Duration(job.Duration) * time.Second
		if duration <= 0 {
			duration = time.Second
		}
		select {
		case <-time.After(duration):
		case <-s.ctx.Done():
			return
		}
		screen.mu.Lock()
		if screen.generation != generation {
			screen.mu.Unlock()
			return
		}
		screen.playing = false
		signalScreenChangedLocked(screen)
		screen.mu.Unlock()
		s.broadcast(clients, map[string]interface{}{"type": "complete", "jobId": job.ID})
		if s.onJob != nil {
			s.onJob(job, "completed")
		}
		s.emitStatus(id)
	}
}

func signalScreenChangedLocked(screen *screenState) {
	close(screen.changed)
	screen.changed = make(chan struct{})
}

func (s *Server) broadcast(clients []*websocket.Conn, payload interface{}) {
	data, _ := json.Marshal(payload)
	for _, client := range clients {
		_ = client.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_ = client.WriteMessage(websocket.TextMessage, data)
	}
}

func (s *Server) Screens() []domain.OverlayScreen {
	result := make([]domain.OverlayScreen, 0, 8)
	for id := 1; id <= 8; id++ {
		screen := s.screens[id]
		screen.mu.Lock()
		status := "offline"
		if len(screen.clients) > 0 {
			status = "ready"
		}
		if screen.playing {
			status = "playing"
		}
		result = append(result, domain.OverlayScreen{ID: id, QueueLimit: screen.queueLimit, QueueDepth: len(screen.queue), Status: status, URL: s.URL(id)})
		screen.mu.Unlock()
	}
	return result
}
func (s *Server) emitStatus(id int) {
	if s.onStatus == nil {
		return
	}
	for _, screen := range s.Screens() {
		if screen.ID == id {
			s.onStatus(screen)
			return
		}
	}
}
