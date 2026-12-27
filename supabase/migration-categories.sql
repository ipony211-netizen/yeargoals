-- 新增目标分类字段：在 Supabase 控制台 → SQL Editor 执行一次即可。
-- 已有的目标会自动归到「其他」，不影响原有数据。

alter table public.goals
  add column if not exists category text not null default '其他';
