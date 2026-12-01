namespace $.$$ {
	type Job = ReturnType<typeof $starterkit_system_queue_list>['admin']['jobQueue']['nodes'][number]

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

		override foot() {
			return this.queue().totalCount > this.jobs().length ? [this.Total()] : []
		}

		override total_text() {
			return `Newest ${this.jobs().length} of ${this.queue().totalCount}`
		}
	}
}
