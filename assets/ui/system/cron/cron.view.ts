namespace $.$$ {
	type Run = NonNullable<ReturnType<typeof $starterkit_system_cron_list>['admin']['cronJobs'][number]['lastRun']>

	export class $starterkit_system_cron extends $.$starterkit_system_cron {
		@$mol_mem
		jobs() {
			return $starterkit_system_cron_list().admin.cronJobs
		}

		override rows() {
			return this.jobs().map((_, index) => this.Row(index))
		}

		job(index: number) {
			return this.jobs()[index]
		}

		last_run(index: number) {
			return this.job(index).lastRun ?? null
		}

		override row_content(index: number) {
			const cells = [
				this.Job(index),
				this.Schedule(index),
				this.Next(index),
				this.Last(index),
				this.Outcome(index),
				this.Took(index),
			]

			return this.last_run(index)?.error ? [...cells, this.Error(index)] : cells
		}

		override row_job(index: number) {
			return this.job(index).id
		}

		override row_schedule(index: number) {
			return this.job(index).spec
		}

		override row_next(index: number) {
			return this.job(index).nextRunAt?.formatted ?? ''
		}

		override row_last(index: number) {
			return this.last_run(index)?.startedAt.formatted ?? ''
		}

		override row_outcome(index: number) {
			const run = this.last_run(index)
			return run ? this.outcome_title(run.outcome) : this.never_ran()
		}

		override row_tone(index: number) {
			const run = this.last_run(index)
			return run ? this.outcome_tone(run.outcome) : 'neutral'
		}

		override row_took(index: number) {
			return this.last_run(index)?.duration.formatted ?? '-'
		}

		override row_error(index: number) {
			return this.last_run(index)?.error ?? ''
		}

		outcome_title(outcome: Run['outcome']): string {
			switch (outcome) {
				case JobRunOutcome.SUCCEEDED:
					return this.outcome_succeeded()
				case JobRunOutcome.FAILED:
					return this.outcome_failed()
				case JobRunOutcome.PANICKED:
					return this.outcome_panicked()
			}
		}

		outcome_tone(outcome: Run['outcome']): $airkit_tone {
			return outcome === JobRunOutcome.SUCCEEDED ? 'ok' : 'bad'
		}
	}
}
