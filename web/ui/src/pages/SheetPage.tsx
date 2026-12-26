import { useCallback, useEffect } from 'react'
import { api } from '../api'
import { SheetView } from '../SheetView'
import { t } from '../strings'
import { LoadState, useLoad } from '../ui'

export function SheetPage({ id }: { id: number }) {
  const { data, error, reload } = useLoad(useCallback(() => api.character(id), [id]))
  const name = data?.sheet.profile.name
  useEffect(() => {
    if (name) document.title = `${name} – ${t.app}`
    return () => {
      document.title = t.app
    }
  }, [name])
  if (!data) return <main className="narrow"><LoadState error={error} reload={reload} /></main>
  return <SheetView sheet={data.sheet} fileURL={api.fileURL(id)} />
}
