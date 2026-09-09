-- LiveFlow Studio account authorization.
-- Re-run this entire file in Supabase SQL Editor after every authorization update.
-- Supabase Auth owns credentials and sessions. LiveFlow stores one account row
-- per Auth user, one active Supabase session, and one stable public Overlay ID.

create extension if not exists pgcrypto with schema extensions;

create table if not exists public.liveflow_accounts (
  user_id uuid primary key references auth.users(id) on delete cascade,
  tiktok_username text not null unique,
  overlay_id text,
  active boolean not null default true,
  expires_at timestamptz,
  active_session_id uuid,
  active_session_started_at timestamptz,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint liveflow_accounts_username_format
    check (tiktok_username = lower(tiktok_username) and tiktok_username ~ '^[a-z0-9._]{2,24}$')
);

-- Compatibility with accounts created by earlier releases.
alter table public.liveflow_accounts
  add column if not exists expires_at timestamptz,
  add column if not exists overlay_id text,
  add column if not exists active_session_id uuid,
  add column if not exists active_session_started_at timestamptz;

create unique index if not exists liveflow_accounts_overlay_id_key
on public.liveflow_accounts (overlay_id);

-- Overlay IDs are public routing identifiers, not authentication secrets. The
-- advisory lock makes generation collision-safe even when Admin creates two
-- accounts concurrently.
create or replace function public.generate_liveflow_overlay_id()
returns text
language plpgsql
volatile
security definer
set search_path = ''
as $$
declare
  candidate text;
begin
  perform pg_catalog.pg_advisory_xact_lock(1279877177);
  loop
    candidate := pg_catalog.lpad(
      pg_catalog.floor(pg_catalog.random() * 100000000)::bigint::text,
      8,
      '0'
    );
    exit when not exists (
      select 1
      from public.liveflow_accounts as account
      where account.overlay_id = candidate
    );
  end loop;
  return candidate;
end;
$$;

revoke all on function public.generate_liveflow_overlay_id() from public, anon, authenticated;
grant execute on function public.generate_liveflow_overlay_id() to service_role;

-- Backfill existing accounts one row at a time so the unique index observes
-- every generated value before the next account is assigned.
do $backfill_overlay_ids$
declare
  account_user_id uuid;
begin
  for account_user_id in
    select user_id
    from public.liveflow_accounts
    where overlay_id is null
    order by user_id
  loop
    update public.liveflow_accounts
    set overlay_id = public.generate_liveflow_overlay_id(),
        updated_at = now()
    where user_id = account_user_id;
  end loop;
end
$backfill_overlay_ids$;

alter table public.liveflow_accounts
  alter column overlay_id set default public.generate_liveflow_overlay_id(),
  alter column overlay_id set not null;

alter table public.liveflow_accounts
  drop constraint if exists liveflow_accounts_overlay_id_format;
alter table public.liveflow_accounts
  add constraint liveflow_accounts_overlay_id_format
  check (overlay_id ~ '^[0-9]{8}$');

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

-- Clients can read only their own public assignment. Session activation and
-- username changes remain RPC-only so request JWT claims stay authoritative.
revoke all on public.liveflow_accounts from anon, authenticated;
grant select (user_id, tiktok_username, overlay_id, active, expires_at)
on public.liveflow_accounts
to authenticated;

drop policy if exists "Users can read their own LiveFlow account" on public.liveflow_accounts;
drop policy if exists "Deny direct client access" on public.liveflow_accounts;
create policy "Users can read their own LiveFlow account"
on public.liveflow_accounts
for select
to authenticated
using ((select auth.uid()) = user_id);

-- A login activation is accepted only for a real Supabase Auth session owned by
-- the caller. Comparing auth.sessions.created_at prevents an older session from
-- reclaiming the account after a newer login became active.
create or replace function public.activate_my_liveflow_session()
returns jsonb
language plpgsql
volatile
security definer
set search_path = ''
as $$
declare
  requested_session_id uuid;
  requested_session_started_at timestamptz;
  account public.liveflow_accounts%rowtype;
begin
  if auth.uid() is null then
    raise exception using errcode = '42501', message = 'Authentication is required.';
  end if;

  begin
    requested_session_id := nullif(auth.jwt() ->> 'session_id', '')::uuid;
  exception when invalid_text_representation then
    requested_session_id := null;
  end;

  if requested_session_id is null then
    raise exception using errcode = '42501', message = 'The authenticated session is invalid.';
  end if;

  select session.created_at
  into requested_session_started_at
  from auth.sessions as session
  where session.id = requested_session_id
    and session.user_id = auth.uid()
  limit 1;

  if requested_session_started_at is null then
    raise exception using errcode = '42501', message = 'The authenticated session is no longer active.';
  end if;

  update public.liveflow_accounts as current_account
  set active_session_id = requested_session_id,
      active_session_started_at = requested_session_started_at,
      updated_at = now()
  where current_account.user_id = auth.uid()
    and current_account.active = true
    and (current_account.expires_at is null or current_account.expires_at > now())
    and (
      current_account.active_session_id = requested_session_id
      or current_account.active_session_started_at is null
      or requested_session_started_at >= current_account.active_session_started_at
    )
  returning current_account.* into account;

  if account.user_id is null then
    select current_account.*
    into account
    from public.liveflow_accounts as current_account
    where current_account.user_id = auth.uid()
    limit 1;
  end if;

  if account.user_id is null then
    return null;
  end if;

  return jsonb_build_object(
    'tiktok_username', account.tiktok_username,
    'overlay_id', account.overlay_id,
    'active', account.active,
    'expires_at', account.expires_at,
    'expired', account.expires_at is not null and account.expires_at <= now(),
    'session_active', account.active_session_id = requested_session_id
      and exists (
        select 1 from auth.sessions as session
        where session.id = requested_session_id and session.user_id = auth.uid()
      )
  );
end;
$$;

revoke all on function public.activate_my_liveflow_session() from public, anon;
grant execute on function public.activate_my_liveflow_session() to authenticated;

-- Read current account status without changing which login is active.
create or replace function public.get_my_liveflow_access()
returns jsonb
language plpgsql
stable
security definer
set search_path = ''
as $$
declare
  requested_session_id uuid;
  account public.liveflow_accounts%rowtype;
begin
  if auth.uid() is null then
    return null;
  end if;

  begin
    requested_session_id := nullif(auth.jwt() ->> 'session_id', '')::uuid;
  exception when invalid_text_representation then
    requested_session_id := null;
  end;

  select current_account.*
  into account
  from public.liveflow_accounts as current_account
  where current_account.user_id = auth.uid()
  limit 1;

  if account.user_id is null then
    return null;
  end if;

  return jsonb_build_object(
    'tiktok_username', account.tiktok_username,
    'overlay_id', account.overlay_id,
    'active', account.active,
    'expires_at', account.expires_at,
    'expired', account.expires_at is not null and account.expires_at <= now(),
    'session_active', requested_session_id is not null
      and account.active_session_id = requested_session_id
      and exists (
        select 1 from auth.sessions as session
        where session.id = requested_session_id and session.user_id = auth.uid()
      )
  );
end;
$$;

revoke all on function public.get_my_liveflow_access() from public, anon;
grant execute on function public.get_my_liveflow_access() to authenticated;

-- The Worker uses this narrow RPC to authorize an active publisher against its
-- stable numeric route without exposing another account's identifier.
create or replace function public.get_my_liveflow_overlay_id()
returns text
language plpgsql
stable
security definer
set search_path = ''
as $$
declare
  access jsonb;
begin
  access := public.get_my_liveflow_access();
  if access is null
    or coalesce((access ->> 'active')::boolean, false) is false
    or coalesce((access ->> 'expired')::boolean, false) is true
    or coalesce((access ->> 'session_active')::boolean, false) is false then
    return null;
  end if;
  return access ->> 'overlay_id';
end;
$$;

revoke all on function public.get_my_liveflow_overlay_id() from public, anon;
grant execute on function public.get_my_liveflow_overlay_id() to authenticated;

-- Active users may change only their own TikTok assignment from the currently
-- active Supabase session. Overlay ID remains unchanged.
drop function if exists public.update_my_tiktok_username(text, text, text);
drop function if exists public.update_my_tiktok_username(text);
create function public.update_my_tiktok_username(p_tiktok_username text)
returns jsonb
language plpgsql
volatile
security definer
set search_path = ''
as $$
declare
  normalized_username text := lower(trim(leading '@' from trim(p_tiktok_username)));
  requested_session_id uuid;
  updated_account public.liveflow_accounts%rowtype;
begin
  if auth.uid() is null then
    raise exception using errcode = '42501', message = 'Authentication is required.';
  end if;
  if normalized_username !~ '^[a-z0-9._]{2,24}$' then
    raise exception using errcode = '22023', message = 'TikTok username must contain 2-24 letters, numbers, dots, or underscores.';
  end if;

  begin
    requested_session_id := nullif(auth.jwt() ->> 'session_id', '')::uuid;
  exception when invalid_text_representation then
    requested_session_id := null;
  end;

  update public.liveflow_accounts as account
  set tiktok_username = normalized_username,
      updated_at = now()
  where account.user_id = auth.uid()
    and account.active = true
    and (account.expires_at is null or account.expires_at > now())
    and requested_session_id is not null
    and account.active_session_id = requested_session_id
    and exists (
      select 1 from auth.sessions as session
      where session.id = requested_session_id and session.user_id = auth.uid()
    )
  returning account.* into updated_account;

  if updated_account.user_id is null then
    raise exception using errcode = '42501', message = 'This account is inactive, expired, or this login was replaced by a newer session.';
  end if;

  return jsonb_build_object(
    'tiktok_username', updated_account.tiktok_username,
    'overlay_id', updated_account.overlay_id,
    'active', updated_account.active,
    'expires_at', updated_account.expires_at,
    'expired', updated_account.expires_at is not null and updated_account.expires_at <= now(),
    'session_active', true
  );
exception
  when unique_violation then
    raise exception using errcode = '23505', message = 'This TikTok username is already linked to another account.';
end;
$$;

revoke all on function public.update_my_tiktok_username(text) from public, anon;
grant execute on function public.update_my_tiktok_username(text) to authenticated;

-- Remove the device-bound authorization contract after all replacement
-- functions exist, keeping this migration fail-closed if an earlier step fails.
drop function if exists public.claim_my_liveflow_device(text, text);
drop function if exists public.reset_liveflow_device(uuid);
drop function if exists public.get_my_tiktok_username();
drop function if exists public.get_my_tiktok_username(text);
drop function if exists public.get_my_tiktok_username(text, text);

alter table public.liveflow_accounts
  drop constraint if exists liveflow_accounts_device_hash_format,
  drop constraint if exists liveflow_accounts_ip_hash_format,
  drop constraint if exists liveflow_accounts_device_ip_pair,
  drop column if exists device_token_hash,
  drop column if exists ip_address_hash,
  drop column if exists revoked_device_token_hashes,
  drop column if exists device_bound_at;

-- Retired pre-account-scope objects.
drop function if exists public.is_tiktok_username_allowed(text);
do $cleanup$
begin
  if to_regprocedure('public.rls_auto_enable()') is not null then
    execute 'revoke all on function public.rls_auto_enable() from public, anon, authenticated';
  end if;
end
$cleanup$;
drop table if exists public.allowed_tiktok_users;

-- Example: authorize an existing Supabase Auth user permanently. overlay_id is
-- generated automatically and remains stable when the TikTok username changes.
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
