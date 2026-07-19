-- LiveFlow Studio account authorization.
-- Re-run this file in Supabase SQL Editor after every authorization schema update.

create table if not exists public.allowed_tiktok_users (
  id uuid primary key,
  username text not null,
  normalized_username text generated always as (
    lower(ltrim(btrim(username), '@'))
  ) stored unique,
  enabled boolean not null default true,
  expires_at timestamptz,
  notes text,
  created_at timestamptz not null default now()
);

create table if not exists public.liveflow_accounts (
  user_id uuid primary key references auth.users(id) on delete cascade,
  tiktok_username text not null unique,
  active boolean not null default true,
  expires_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint liveflow_accounts_username_format
    check (tiktok_username = lower(tiktok_username) and tiktok_username ~ '^[a-z0-9._]{2,24}$')
);

alter table public.liveflow_accounts
  add column if not exists expires_at timestamptz;

-- One-time compatibility migration from the old username-scoped expiry.
-- Trial duration now belongs to auth.users/liveflow_accounts so changing a
-- TikTok username does not reset or transfer the account's access period.
update public.liveflow_accounts as account
set expires_at = allowed.expires_at
from public.allowed_tiktok_users as allowed
where account.tiktok_username = allowed.normalized_username
  and account.expires_at is null
  and allowed.expires_at is not null;

update public.allowed_tiktok_users
set expires_at = null
where expires_at is not null;

alter table public.liveflow_accounts enable row level security;
alter table public.allowed_tiktok_users enable row level security;

-- Client applications may only resolve their assignment through the RPC below.
-- Admin operations continue to use a Supabase secret/service-role key server-side.
revoke all on public.liveflow_accounts from anon, authenticated;
revoke all on public.allowed_tiktok_users from anon, authenticated;

drop policy if exists "Users can read their own LiveFlow account" on public.liveflow_accounts;

create or replace function public.get_my_tiktok_username()
returns text
language sql
stable
security definer
set search_path = ''
as $$
  select account.tiktok_username
  from public.liveflow_accounts as account
  inner join public.allowed_tiktok_users as allowed
    on allowed.normalized_username = account.tiktok_username
  where account.user_id = auth.uid()
    and account.active = true
    and allowed.enabled = true
    and (account.expires_at is null or account.expires_at > now())
  limit 1;
$$;

revoke all on function public.get_my_tiktok_username() from public, anon;
grant execute on function public.get_my_tiktok_username() to authenticated;

-- Detailed account status for the desktop login page. The existing username
-- RPC remains available for Cloudflare and other authorization consumers.
create or replace function public.get_my_liveflow_access()
returns jsonb
language sql
stable
security definer
set search_path = ''
as $$
  select jsonb_build_object(
    'tiktok_username', account.tiktok_username,
    'active', account.active and coalesce(allowed.enabled, false),
    'expires_at', account.expires_at,
    'expired', account.expires_at is not null and account.expires_at <= now()
  )
  from public.liveflow_accounts as account
  left join public.allowed_tiktok_users as allowed
    on allowed.normalized_username = account.tiktok_username
  where account.user_id = auth.uid()
  limit 1;
$$;

revoke all on function public.get_my_liveflow_access() from public, anon;
grant execute on function public.get_my_liveflow_access() to authenticated;

-- After inviting a buyer in Authentication > Users, authorize and assign username:
-- insert into public.allowed_tiktok_users (id, username, enabled)
-- values (gen_random_uuid(), 'buyer_tiktok_username', true)
-- on conflict (normalized_username) do update
-- set enabled = excluded.enabled;
--
-- Trial example (replace interval with the desired number of days):
-- insert into public.liveflow_accounts (user_id, tiktok_username, active, expires_at)
-- select id, 'buyer_tiktok_username', true, now() + interval '7 days'
-- from auth.users
-- where email = 'buyer@example.com'
-- on conflict (user_id) do update
-- set tiktok_username = excluded.tiktok_username,
--     active = excluded.active,
--     expires_at = excluded.expires_at,
--     updated_at = now();
