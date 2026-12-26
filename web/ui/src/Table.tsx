import { type ReactNode, useState } from 'react'
import Markdown from 'react-markdown'
import { ItemName } from './controls'
import { t } from './strings'
import type { Item, ListName } from './types'
import { visibleRows } from './tree'

export interface Column<T> {
  label: string
  value: (row: T) => ReactNode
  text?: boolean
}

/** A table whose first column names the row. On a narrow screen the other columns wrap below it, with their labels. */
export function Table<T>(props: {
  caption: string
  rows: T[]
  first: Column<T>
  columns: Column<T>[]
  rowKey: (row: T, index: number) => string | number
  rowClass?: (row: T) => string
}) {
  // A column nothing has a value in only takes up space.
  const columns = props.columns.filter((column) => props.rows.some((row) => !isEmpty(column.value(row))))
  return (
    <table>
      <caption>{props.caption}</caption>
      <thead>
        <tr>
          <th scope="col" className="text">{props.first.label}</th>
          {columns.map((column) => (
            <th key={column.label} scope="col" className={column.text ? 'text' : undefined}>{column.label}</th>
          ))}
        </tr>
      </thead>
      <tbody>
        {props.rows.map((row, index) => (
          <tr key={props.rowKey(row, index)} className={props.rowClass?.(row)}>
            <th scope="row" className="text">{props.first.value(row)}</th>
            {columns.map((column) => {
              const value = column.value(row)
              return (
                <td key={column.label} data-label={column.label} className={cellClass(column.text, isEmpty(value))}>
                  {value}
                </td>
              )
            })}
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function isEmpty(value: ReactNode): boolean {
  return value === '' || value === null || value === undefined || value === false
}

function cellClass(text: boolean | undefined, empty: boolean): string {
  return [text && 'text', empty && 'empty'].filter(Boolean).join(' ')
}

/** A table of a sheet's items, whose containers can be collapsed. */
export function ItemTable<T extends Item>(props: {
  list: ListName
  caption: string
  rows: T[]
  columns: Column<T>[]
  extra?: (row: T) => ReactNode
  rowClass?: (row: T) => string
}) {
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(new Set())
  function toggle(id: string) {
    const next = new Set(collapsed)
    if (!next.delete(id)) next.add(id)
    setCollapsed(next)
  }
  return (
    <Table
      caption={props.caption}
      rows={visibleRows(props.rows, collapsed)}
      rowKey={(row) => row.id}
      rowClass={(row) => [row.container && 'container', props.rowClass?.(row)].filter(Boolean).join(' ')}
      first={{
        label: t.cols.name,
        value: (row) => (
          <div className="item" style={{ paddingInlineStart: `${row.depth * 1.1}rem` }}>
            {row.container && (
              <button
                type="button"
                className="toggle"
                aria-expanded={!collapsed.has(row.id)}
                aria-label={`${collapsed.has(row.id) ? t.expand : t.collapse}: ${row.name}`}
                onClick={() => toggle(row.id)}
              />
            )}
            <div>
              <ItemName list={props.list} row={row} />
              {props.extra?.(row)}
              {row.modifiers && <p>{row.modifiers}</p>}
              {row.notes && <div className="markdown"><Markdown>{row.notes}</Markdown></div>}
              {row.problem && <p className="problem">{t.problem}: {row.problem}</p>}
            </div>
          </div>
        ),
      }}
      columns={[...props.columns, { label: t.cols.ref, value: (row) => row.pageRef }]}
    />
  )
}
