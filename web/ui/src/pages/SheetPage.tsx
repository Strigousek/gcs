import { useEffect, useState, useSyncExternalStore } from 'react'
import { api } from '../api'
import { EditingContext } from '../controls'
import { Editor } from '../editor'
import { EditDialog, type FormTarget } from '../ItemForm'
import { SheetView } from '../SheetView'
import { errorText, t } from '../strings'
import { LoadState } from '../ui'

const refreshInterval = 10_000

export function SheetPage({ id }: { id: number }) {
  const [editor] = useState(() => new Editor(id))
  const { opened, loadError, failures, saving } = useSyncExternalStore(editor.subscribe, editor.getState)
  const [full, setFull] = useState(false)
  const [form, setForm] = useState<FormTarget>()
  const unsaved = saving || failures.length > 0

  useEffect(() => {
    void editor.load()
    const refresh = () => {
      if (document.visibilityState === 'visible') void editor.refresh()
    }
    const timer = window.setInterval(refresh, refreshInterval)
    document.addEventListener('visibilitychange', refresh)
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', refresh)
    }
  }, [editor])

  useEffect(() => {
    if (!unsaved) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [unsaved])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const inField = event.target instanceof Element && event.target.closest('input:not([type=checkbox]), textarea, select, dialog')
      if (inField || !(event.ctrlKey || event.metaKey) || event.altKey) return
      const key = event.key.toLowerCase()
      const redo = key === 'y' || (key === 'z' && event.shiftKey)
      if (!redo && key !== 'z') return
      event.preventDefault()
      const character = editor.getState().opened?.character
      if (redo) {
        if (character?.canRedo) editor.redo()
      } else if (character?.canUndo) editor.undo()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [editor])

  const name = opened?.sheet.profile.name
  useEffect(() => {
    if (name) document.title = `${name} – ${t.app}`
    return () => {
      document.title = t.app
    }
  }, [name])

  if (!opened) return <main className="narrow"><LoadState error={loadError} reload={() => void editor.load()} /></main>
  const { character, sheet } = opened
  return (
    <EditingContext value={{ editor, full, open: setForm }}>
      <SheetView
        sheet={sheet}
        fileURL={api.fileURL(id)}
        tools={(
          <div className="tools">
            <span role="status" className="muted">{saving ? t.saving : character.canUndo && !failures.length ? t.saved : ''}</span>
            <button type="button" className="icon" aria-label={t.undo} title={t.undo} disabled={!character.canUndo} onClick={() => editor.undo()}>↶</button>
            <button type="button" className="icon" aria-label={t.redo} title={t.redo} disabled={!character.canRedo} onClick={() => editor.redo()}>↷</button>
            <button type="button" aria-pressed={full} onClick={() => setFull(!full)}>{full ? t.done : t.edit}</button>
          </div>
        )}
      />
      {failures.length > 0 && (
        <div className="failures" role="alert">
          <p>
            {failures.some(({ edit }) => edit) && <b>{t.notSaved(failures.length)} </b>}
            {errorText(failures[0].error.code, failures[0].error.field)}
          </p>
          <div className="actions">
            {failures.some(({ edit, error }) => edit && canSucceedLater(error.code)) ? (
              <>
                <button type="button" className="primary" onClick={() => editor.sendFailedAgain()}>{t.sendAgain}</button>
                <button type="button" onClick={() => editor.dismissFailures()}>{t.discard}</button>
              </>
            ) : <button type="button" onClick={() => editor.dismissFailures()}>{t.dismiss}</button>}
          </div>
        </div>
      )}
      {form && <EditDialog target={form} sheet={sheet} editor={editor} onClose={() => setForm(undefined)} />}
    </EditingContext>
  )
}

function canSucceedLater(code: string): boolean {
  return code === 'network' || code === 'internal'
}
