import { Icon } from '../../ui'

export const ReadOnlyNote = () => (
  <p className="al-note">
    <Icon name="info" size={14} />
    <span>
      Editing rules and sinks arrives in a later version; they are read from the server configuration.
    </span>
  </p>
)
