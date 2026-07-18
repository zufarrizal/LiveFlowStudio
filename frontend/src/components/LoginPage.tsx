import {useState, type FormEvent} from 'react';
import {Eye, EyeOff, LoaderCircle, LockKeyhole, LogIn, LogOut, ShieldCheck} from 'lucide-react';
import type {AuthState} from '../types';

type LoginPageProps = {
  state: AuthState;
  loading: boolean;
  onLogin: (email: string, password: string) => Promise<void>;
  onLogout: () => Promise<void>;
};

export function LoginPage({state, loading, onLogin, onLogout}: LoginPageProps) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState('');

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setError('');
    try {
      await onLogin(email, password);
    } catch (reason) {
      setError(String(reason).replace(/^Error:\s*/, ''));
    }
  };

  return <main className="login-page">
    <section className="login-card">
      <div className="login-brand"><span><LockKeyhole size={27}/></span><div><h1>LiveFlow Studio</h1><p>Desktop automation for TikTok LIVE</p></div></div>
      {state.authenticated ? <div className="login-account-state">
        <ShieldCheck size={38}/>
        <h2>Account awaiting access</h2>
        <p>{state.message}</p>
        <div><span>Signed in as</span><strong>{state.email}</strong></div>
        <button className="login-secondary" disabled={loading} onClick={() => void onLogout()} type="button"><LogOut size={17}/>Sign out</button>
      </div> : <form className="login-form" onSubmit={submit}>
        <div><h2>Sign in</h2><p>Use the account invited and enabled by Admin.</p></div>
        <label><span>Email</span><input autoComplete="email" disabled={loading} onChange={(event) => setEmail(event.target.value)} placeholder="name@example.com" type="email" value={email}/></label>
        <label><span>Password</span><span className="login-password"><input autoComplete="current-password" disabled={loading} onChange={(event) => setPassword(event.target.value)} placeholder="Enter your password" type={showPassword ? 'text' : 'password'} value={password}/><button aria-label={showPassword ? 'Hide password' : 'Show password'} onClick={() => setShowPassword((visible) => !visible)} type="button">{showPassword ? <EyeOff size={17}/> : <Eye size={17}/>}</button></span></label>
        {(error || state.message) && <p className={error ? 'login-message error' : 'login-message'}>{error || state.message}</p>}
        <button className="login-submit" disabled={loading || !email.trim() || !password} type="submit">{loading ? <LoaderCircle className="spin" size={18}/> : <LogIn size={18}/>}Sign in</button>
        <small>Registration is managed by Admin. There is no public sign-up from this application.</small>
      </form>}
    </section>
  </main>;
}
