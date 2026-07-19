-- LiveFlow Studio account authorization.
-- Re-run this entire file in Supabase SQL Editor after every authorization update.
-- Supabase Auth keeps credentials in auth.users. LiveFlow uses exactly one
-- application table, public.liveflow_accounts, for authorization and TikTok mapping.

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

-- Compatibility with installations created before trial accounts existed.
-- This statement must run before any function or migration reads expires_at.
alter table public.liveflow_accounts
  add column if not exists expires_at timestamptz;

-- One-time migration from the former two-table design. Dynamic SQL keeps this
-- script re-runnable after allowed_tiktok_users has already been removed.
do $migration$
begin
  if to_regclass('public.allowed_tiktok_users') is not null then
    execute $sql$
      update public.liveflow_accounts as account
      set active = account.active and allowed.enabled,
          expires_at = coalesce(account.expires_at, allowed.expires_at),
          updated_at = now()
      from public.allowed_tiktok_users as allowed
      where account.tiktok_username = allowed.normalized_username
    $sql$;
  end if;
end
$migration$;

alter table public.liveflow_accounts enable row level security;

-- Authenticated clients receive read-only access to their own non-secret account
-- assignment. Admin operations use a Supabase secret/service-role key server-side.
revoke all on public.liveflow_accounts from anon, authenticated;
grant select (user_id, tiktok_username, active, expires_at)
on public.liveflow_accounts
to authenticated;

drop policy if exists "Users can read their own LiveFlow account" on public.liveflow_accounts;
drop policy if exists "Deny direct client access" on public.liveflow_accounts;

-- RLS limits the read-only grant above to the signed-in user's stable owner ID.
-- No INSERT, UPDATE, or DELETE grant/policy is provided to client roles.
create policy "Users can read their own LiveFlow account"
on public.liveflow_accounts
for select
to authenticated
using ((select auth.uid()) = user_id);

create or replace function public.get_my_tiktok_username()
returns text
language sql
stable
security invoker
set search_path = ''
as $$
  select account.tiktok_username
  from public.liveflow_accounts as account
  where account.user_id = auth.uid()
    and account.active = true
    and (account.expires_at is null or account.expires_at > now())
  limit 1;
$$;

revoke all on function public.get_my_tiktok_username() from public, anon;
grant execute on function public.get_my_tiktok_username() to authenticated;

-- Detailed status used by the desktop login page. The username-only RPC stays
-- available for Cloudflare Worker and other authorization consumers.
create or replace function public.get_my_liveflow_access()
returns jsonb
language sql
stable
security invoker
set search_path = ''
as $$
  select jsonb_build_object(
    'tiktok_username', account.tiktok_username,
    'active', account.active,
    'expires_at', account.expires_at,
    'expired', account.expires_at is not null and account.expires_at <= now()
  )
  from public.liveflow_accounts as account
  where account.user_id = auth.uid()
  limit 1;
$$;

revoke all on function public.get_my_liveflow_access() from public, anon;
grant execute on function public.get_my_liveflow_access() to authenticated;

-- Remove the obsolete username allowlist RPC from the former two-table design.
-- No current application or Worker calls this function.
drop function if exists public.is_tiktok_username_allowed(text);

-- rls_auto_enable may be attached to a database event trigger. Keep the helper
-- intact, but prevent it from being invoked through the public Data API.
do $cleanup$
begin
  if to_regprocedure('public.rls_auto_enable()') is not null then
    execute 'revoke all on function public.rls_auto_enable() from public, anon, authenticated';
  end if;
end
$cleanup$;

-- Both RPCs no longer depend on the former table, so it can now be removed
-- without CASCADE and without dropping either function.
drop table if exists public.allowed_tiktok_users;

-- Example: authorize an existing Supabase Auth user permanently.
-- insert into public.liveflow_accounts (user_id, tiktok_username, active, expires_at)
-- select id, 'buyer_tiktok_username', true, null
-- from auth.users
-- where email = 'buyer@example.com'
-- on conflict (user_id) do update
-- set tiktok_username = excluded.tiktok_username,
--     active = excluded.active,
--     expires_at = excluded.expires_at,
--     updated_at = now();
--
-- For a trial, replace null above with: now() + interval '7 days'
