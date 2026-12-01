-- migrate:up

create table job_runs (
  id integer primary key autoincrement,
  job text not null,
  outcome text not null check (outcome in ('succeeded', 'failed', 'panicked')),
  started_at integer not null,
  finished_at integer not null,
  duration_ms integer not null,
  error text
) strict;

create index job_runs_by_job on job_runs (job, id);

create index job_runs_by_finished_at on job_runs (finished_at);

-- migrate:down

drop table job_runs;
