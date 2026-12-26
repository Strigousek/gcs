import { useRef, useState } from 'react'
import { api, errorCode, newKey } from '../api'
import { Dialog } from '../ItemForm'
import { Link, navigate } from '../router'
import { errorText, t } from '../strings'
import type { User } from '../types'
import { ErrorMessage, Field, Form, LoadState, useLoad } from '../ui'

/** The loot the GM has prepared. Players only see what the GM shows them. */
export function LootPage({ user }: { user: User }) {
  const { data, error, reload } = useLoad(api.loot)
  const input = useRef<HTMLInputElement>(null)
  const [creating, setCreating] = useState(false)
  const [failure, setFailure] = useState('')
  /** What was chosen, by ID, which shows before the list is loaded again. */
  const [shared, setShared] = useState<Record<number, boolean>>({})
  const gm = user.role === 'gm'

  async function attempt(action: () => Promise<unknown>) {
    setFailure('')
    try {
      await action()
    } catch (reason) {
      setShared({})
      setFailure(errorText(errorCode(reason) === 'invalid_file' ? 'not_loot' : errorCode(reason)))
    }
    reload()
  }

  return (
    <main>
      <div className="heading">
        <h1 className="grow">{t.loot.title}</h1>
        {gm && (
          <>
            <button type="button" className="primary" onClick={() => setCreating(true)}>{t.loot.create}</button>
            <button type="button" onClick={() => input.current?.click()}>{t.loot.upload}</button>
            <input
              ref={input}
              type="file"
              hidden
              onChange={(event) => {
                const file = event.target.files?.[0]
                event.target.value = ''
                if (file) void attempt(() => api.uploadLoot(file))
              }}
            />
          </>
        )}
      </div>
      {creating && <NewLoot onClose={() => setCreating(false)} />}
      {failure && <p className="error" role="alert">{failure}</p>}
      {!data ? <LoadState error={error} reload={reload} /> : (
        <>
          <ErrorMessage code={error} />
          {data.length === 0 && <p>{t.loot.none}</p>}
          <ul className="characters">
            {data.map((one) => (
              <li key={one.id}>
                <Link href={`/characters/${one.id}`} className="character"><strong>{one.name || t.unnamed}</strong></Link>
                {gm && (
                  <>
                    <label className="check">
                      <input
                        type="checkbox"
                        checked={shared[one.id] ?? one.shared}
                        aria-label={`${t.loot.shared}: ${one.name}`}
                        onChange={(event) => {
                          const { checked } = event.target
                          setShared((before) => ({ ...before, [one.id]: checked }))
                          void attempt(() => api.shareLoot(one.id, checked))
                        }}
                      />
                      {t.loot.shared}
                    </label>
                    <a href={api.fileURL(one.id)} download className="button">{t.loot.download}</a>
                    <button
                      type="button"
                      onClick={() => {
                        if (window.confirm(t.confirmRemove(one.name || t.unnamed))) void attempt(() => api.remove(one.id))
                      }}
                    >
                      {t.remove}
                    </button>
                  </>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
    </main>
  )
}

function NewLoot({ onClose }: { onClose: () => void }) {
  const [name, setName] = useState('')
  const [key] = useState(newKey)
  return (
    <Dialog title={t.loot.create} onClose={onClose}>
      <Form
        submit={async () => navigate(`/characters/${(await api.newLoot(key, name)).id}`)}
        label={t.create}
        onCancel={onClose}
      >
        <Field label={t.name} value={name} onChange={setName} />
      </Form>
    </Dialog>
  )
}
