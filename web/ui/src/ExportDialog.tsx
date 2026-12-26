import { api } from './api'
import { Dialog } from './ItemForm'
import { t } from './strings'
import { LoadState, useLoad } from './ui'

/** Prints the sheet or offers it as a file. */
export function ExportDialog({ id, onClose }: { id: number; onClose: () => void }) {
  const { data: templates, error, reload } = useLoad(api.exportTemplates)
  function print() {
    // The page behind an open dialog would not print.
    onClose()
    window.setTimeout(() => window.print())
  }
  return (
    <Dialog title={t.export.title} onClose={onClose}>
      <p><button type="button" className="primary" onClick={print}>{t.export.print}</button></p>
      <p><a href={api.fileURL(id)} download>{t.export.file}</a></p>
      <h3>{t.export.templates}</h3>
      {templates ? (
        <ul className="exports">
          {templates.map((name) => <li key={name}><a href={api.exportURL(id, name)} download>{name}</a></li>)}
          {!templates.length && <li className="muted">{t.export.none}</li>}
        </ul>
      ) : <LoadState error={error} reload={reload} />}
      <div className="actions"><button type="button" onClick={onClose}>{t.export.close}</button></div>
    </Dialog>
  )
}
