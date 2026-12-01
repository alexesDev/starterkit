namespace $.$$ {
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

		override row_job(index: number) {
			return this.job(index).id
		}

		override row_schedule(index: number) {
			return this.job(index).spec
		}

		override row_next(index: number) {
			return this.job(index).nextRunAt?.formatted ?? ''
		}
	}
}
