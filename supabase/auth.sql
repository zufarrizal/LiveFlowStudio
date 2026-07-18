-- LiveFlow Studio account-to-TikTok mapping.
-- Run this once in Supabase SQL Editor.

create table if not exists public.liveflow_accounts (
  user_id uuid primary key references auth.users(id) on delete cascade,
  tiktok_username text not null unique,
  active boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  constraint liveflow_accounts_username_format
    check (tiktok_username = lower(tiktok_username) and tiktok_username ~ '^[a-z0-9._]{2,24}$')
);

alter table public.liveflow_accounts enable row level security;
revoke all on public.liveflow_accounts from anon;
grant select on public.liveflow_accounts to authenticated;

drop policy if exists "Users can read their own LiveFlow account" on public.liveflow_accounts;
create policy "Users can read their own LiveFlow account"
on public.liveflow_accounts
for select
to authenticated
using (user_id = auth.uid());

create or replace function public.get_my_tiktok_username()
returns text
language sql
stable
security definer
set search_path = ''
as $$
  select account.tiktok_username
  from public.liveflow_accounts as account
  where account.user_id = auth.uid()
    and account.active = true
  limit 1;
$$;

revoke all on function public.get_my_tiktok_username() from public, anon;
grant execute on function public.get_my_tiktok_username() to authenticated;

-- After inviting a buyer in Authentication > Users, assign their username:
-- insert into public.liveflow_accounts (user_id, tiktok_username, active)
-- select id, 'buyer_tiktok_username', true
-- from auth.users
-- where email = 'buyer@example.com'
-- on conflict (user_id) do update
-- set tiktok_username = excluded.tiktok_username,
--     active = excluded.active,
--     updated_at = now();
