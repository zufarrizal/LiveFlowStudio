export function OBSSceneEffectConfig() {
  return <div className="conditional-config">
    <label>OBS Scene<select><option>Select...</option><option>Main Scene</option><option>BRB Scene</option></select></label>
    <button className="field-button" type="button">OBS Settings</button>
  </div>;
}

export function OBSSourceEffectConfig() {
  return <div className="conditional-config"><label>OBS Source<select><option>Select...</option><option>Webcam</option><option>Gift Overlay</option></select></label></div>;
}

export function ThirdPartyEffectConfig() {
  return <div className="conditional-config">
    <label>Category<select><option>Select...</option><option>Lighting</option><option>Streaming</option></select></label>
    <label>Action<select><option>Select...</option></select></label>
    <button className="field-button" type="button">Test</button>
  </div>;
}

export function VoicemodEffectConfig() {
  return <div className="conditional-config">
    <label>Voice<select><option>Select...</option></select></label>
    <label>Duration (sec.)<input type="number" defaultValue="10"/></label>
    <button className="field-button" type="button">Test</button>
  </div>;
}

export function StreamerbotEffectConfig() {
  return <div className="conditional-config"><label>Streamer.bot Action<select><option>Select...</option></select></label></div>;
}
