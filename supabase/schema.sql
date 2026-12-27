-- 年度目标 App 的 Supabase 数据库表与行级安全策略
-- 在 Supabase 控制台 → SQL Editor 中整段执行即可。

create table if not exists public.goals (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references auth.users(id) on delete cascade,
  year integer not null check (year between 2000 and 2100),
  title text not null,
  target double precision not null check (target > 0),
  unit text not null default '',
  category text not null default '其他',
  note text not null default '',
  created_at timestamptz not null default now()
);

create table if not exists public.entries (
  id uuid primary key default gen_random_uuid(),
  user_id uuid not null references auth.users(id) on delete cascade,
  goal_id uuid not null references public.goals(id) on delete cascade,
  day date not null,
  amount double precision not null default 0,
  updated_at timestamptz not null default now(),
  unique (goal_id, day)
);

create index if not exists goals_user_year_idx on public.goals (user_id, year);
create index if not exists entries_goal_day_idx on public.entries (goal_id, day);

alter table public.goals enable row level security;
alter table public.entries enable row level security;

drop policy if exists "own goals" on public.goals;
create policy "own goals" on public.goals
  for all
  using (auth.uid() = user_id)
  with check (auth.uid() = user_id);

drop policy if exists "own entries" on public.entries;
create policy "own entries" on public.entries
  for all
  using (auth.uid() = user_id)
  with check (auth.uid() = user_id);

-- 确保登录用户能通过 Data API 访问这两张表（RLS 仍会限制到自己的行）
grant usage on schema public to authenticated;
grant select, insert, update, delete on public.goals, public.entries to authenticated;
