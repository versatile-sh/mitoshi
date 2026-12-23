import { Banner, Note } from '../../ui'
import type { SettingsDoc } from './model'
import type { Saver } from './useSave'

/** Read-only notice, request problem and success line shared by every editable tab. */
export const Feedback = ({ doc, saver }: { doc: SettingsDoc; saver: Saver }) => (
  <>
    {doc.writable ? null : (
      <Banner tone="info" icon="info">
        {doc.readOnlyReason || 'These settings are read only.'}
      </Banner>
    )}
    {saver.problem ? <Banner tone="danger">{saver.problem}</Banner> : null}
    {saver.notice ? <Note icon="check">{saver.notice}</Note> : null}
  </>
)
