namespace $.$$ {
	type Job = ReturnType<typeof $starterkit_system_queue_list>['admin']['jobQueue']['nodes'][number]
	type Run = ReturnType<typeof $starterkit_system_queue_runs>['admin']['jobRuns']['nodes'][number]

	export class $starterkit_system_queue extends $.$starterkit_system_queue {
		@$mol_mem
		queue() {
			return $starterkit_system_queue_list().admin.jobQueue
		}

		jobs() {
			return this.queue().nodes
		}

		override rows() {
			return this.jobs().map((_, index) => this.Row(index))
		}

		job(index: number) {
			return this.jobs()[index]
		}

		override row_job(index: number) {
			return this.job(index).name ?? this.unnamed()
		}

		override row_state(index: number) {
			return this.state_title(this.job(index).state)
		}

		state_title(state: Job['state']): string {
			switch (state) {
				case QueuedJobState.WAITING:
					return this.state_waiting()
				case QueuedJobState.RECEIVED:
					return this.state_received()
				case QueuedJobState.RETRY_DUE:
					return this.state_retry_due()
				case QueuedJobState.EXHAUSTED:
					return this.state_exhausted()
				case QueuedJobState.SET_ASIDE:
					return this.state_set_aside()
			}
		}

		override row_attempts(index: number) {
			const job = this.job(index)
			return `${job.attempts} of ${job.maxAttempts}`
		}

		override row_enqueued(index: number) {
			return this.job(index).enqueuedAt.formatted
		}

		override row_attempted(index: number) {
			const job = this.job(index)
			return job.attempts > 0 ? job.updatedAt.formatted : ''
		}

		override body() {
			const queue = this.queue().totalCount > this.jobs().length
				? [this.Columns(), this.List(), this.Total()]
				: [this.Columns(), this.List()]

			return [...queue, this.Runs()]
		}

		override total_text() {
			return `Newest ${this.jobs().length} of ${this.queue().totalCount}`
		}

		@$mol_mem
		run_history() {
			return $starterkit_system_queue_runs().admin.jobRuns
		}

		override runs(): readonly $airkit_feed_entry[] {
			return this.run_history().nodes.map(run => ({
				time: run.startedAt.formatted,
				who: this.outcome_title(run.outcome),
				what: [run.job, run.duration.formatted, run.error].filter(Boolean).join(' · '),
				tone: run.outcome === JobRunOutcome.SUCCEEDED ? 'ok' as const : 'bad' as const,
			}))
		}

		override runs_content() {
			return this.runs().length ? [this.Runs_feed()] : [this.Runs_empty()]
		}

		override runs_note() {
			const history = this.run_history()
			return history.totalCount > history.nodes.length
				? `newest ${history.nodes.length} of ${history.totalCount}`
				: 'newest first'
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
	}
}
