import { useRef, useState } from 'react'
import { api, errorCode, newKey } from '../api'
import { Dialog } from '../ItemForm'
import { Link, navigate } from '../router'
import { errorText, t } from '../strings'
import type { Character, User } from '../types'
import { ErrorMessage, Field, Form, LoadState, useLoad } from '../ui'

const dateFormat = new Intl.DateTimeFormat('cs', { dateStyle: 'medium', timeStyle: 'short' })

export function Characters({ user }: { user: User }) {
  const { data, error, reload } = useLoad(api.characters)
  const input = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)
  const [creating, setCreating] = useState(false)
  const [failures, setFailures] = useState<string[]>([])

  async function upload(files: File[]) {
    setBusy(true)
    setFailures([])
    const failed: string[] = []
    for (const file of files) {
      try {
        if (!file.name.toLowerCase().endsWith('.gcs')) failed.push(`${file.name}: ${errorText('not_gcs')}`)
        else await api.upload(file)
      } catch (reason) {
        failed.push(`${file.name}: ${errorText(errorCode(reason))}`)
      }
    }
    setFailures(failed)
    setBusy(false)
    reload()
  }

  async function remove(character: Character) {
    if (!window.confirm(t.confirmRemove(character.name || t.unnamed))) return
    setFailures([])
    try {
      await api.remove(character.id)
    } catch (reason) {
      setFailures([errorText(errorCode(reason))])
    }
    reload()
  }

  return (
    <main>
      <div className="heading">
        <h1 className="grow">{t.characters}</h1>
        <button type="button" className="primary" onClick={() => setCreating(true)}>{t.newCharacter}</button>
        <button type="button" disabled={busy} onClick={() => input.current?.click()}>
          {busy ? t.uploading : t.upload}
        </button>
        {/* No accept attribute: phones that do not know the extension would not let the files be picked. */}
        <input
          ref={input}
          type="file"
          multiple
          hidden
          onChange={(event) => {
            const files = [...(event.target.files ?? [])]
            event.target.value = ''
            if (files.length) void upload(files)
          }}
        />
      </div>
      {creating && <NewCharacter onClose={() => setCreating(false)} />}
      {failures.map((failure) => <p key={failure} className="error" role="alert">{failure}</p>)}
      {!data ? <LoadState error={error} reload={reload} /> : (
        <>
          <ErrorMessage code={error} />
          {data.length === 0 && <p>{t.noCharacters}</p>}
          <ul className="characters">
            {data.map((c) => (
              <li key={c.id}>
                <Link href={`/characters/${c.id}`} className="character">
                  <strong>{c.name || t.unnamed}</strong>
                  <span>
                    {user.role === 'gm' && <>{c.ownerName} · </>}
                    {t.points} {c.points} · {t.updated} {dateFormat.format(new Date(c.updatedAt))}
                  </span>
                </Link>
                <a href={api.fileURL(c.id)} download className="button">{t.download}</a>
                <button type="button" onClick={() => void remove(c)}>{t.remove}</button>
              </li>
            ))}
          </ul>
        </>
      )}
    </main>
  )
}

function NewCharacter({ onClose }: { onClose: () => void }) {
  const [name, setName] = useState('')
  const [points, setPoints] = useState('150')
  const [key] = useState(newKey)
  return (
    <Dialog title={t.newCharacter} onClose={onClose}>
      <Form
        submit={async () => navigate(`/characters/${(await api.newCharacter(key, name, points)).id}`)}
        label={t.create}
        onCancel={onClose}
      >
        <Field label={t.name} value={name} onChange={setName} />
        <Field label={t.initialPoints} value={points} onChange={setPoints} />
      </Form>
    </Dialog>
  )
}
