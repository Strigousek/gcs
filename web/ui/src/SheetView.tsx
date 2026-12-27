import type { ReactNode } from 'react'
import Markdown from 'react-markdown'
import { AddButtons, ItemName, Pool, QuickField, Stepper, useEditing } from './controls'
import { groupLabel } from './ItemForm'
import { ItemTable, Table } from './Table'
import { t } from './strings'
import type { Attribute, Equipment, Item, ListName, Modifier, Sheet, Weapon } from './types'

const dateFormat = new Intl.DateTimeFormat('cs', { dateStyle: 'medium' })

export function SheetView({ sheet, tools }: { sheet: Sheet; tools: ReactNode }) {
  const { full, open } = useEditing()
  const c = t.cols
  const points = { label: t.points, value: (row: Item & { points: string }) => row.points }
  const sections: [id: string, label: string, content: ReactNode][] = [
    ['overview', t.overview, <Overview sheet={sheet} />],
  ]
  if (sheet.melee.length + sheet.ranged.length) {
    sections.push(['weapons', t.weapons, <Weapons sheet={sheet} />])
  }
  if (full || sheet.traits.length) {
    sections.push(['traits', t.traits, (
      <ItemList
        list="traits"
        caption={t.traits}
        rows={sheet.traits}
        rowClass={(row) => (row.disabled ? 'disabled' : '')}
        extra={(row) => (
          <>
            {row.disabled && <span className="tag">{t.disabled}</span>}
            {row.userNotes && <p>{row.userNotes}</p>}
          </>
        )}
        columns={[
          {
            label: c.level,
            value: (row) => full && row.fields?.canLevel && (
              <Adjuster list="traits" row={row} field="levels" value={Number(row.fields.levels)} />
            ),
          },
          points,
        ]}
      />
    )])
  }
  if (full || sheet.skills.length) {
    sections.push(['skills', t.skills, (
      <ItemList
        list="skills"
        caption={t.skills}
        rows={sheet.skills}
        columns={[
          { label: c.level, value: (row) => row.level && <b>{row.level}</b> },
          { label: c.relative, value: (row) => row.relativeLevel },
          { label: c.difficulty, value: (row) => row.difficulty },
          {
            label: t.points,
            value: (row) => (full && row.fields && !row.container
              ? <Adjuster list="skills" row={row} field="points" value={Number(row.fields.points)} />
              : row.points),
          },
        ]}
      />
    )])
  }
  if (full || sheet.spells.length) {
    sections.push(['spells', t.spells, (
      <ItemList
        list="spells"
        caption={t.spells}
        rows={sheet.spells}
        columns={[
          { label: c.level, value: (row) => row.level && <b>{row.level}</b> },
          { label: c.relative, value: (row) => row.relativeLevel },
          { label: c.cost, value: (row) => row.cost },
          { label: c.maintain, value: (row) => row.maintain },
          { label: c.time, value: (row) => row.castingTime },
          { label: c.duration, value: (row) => row.duration },
          { label: c.resist, value: (row) => row.resist, text: true },
          { label: c.class, value: (row) => row.class, text: true },
          { label: c.college, value: (row) => row.colleges.join(', '), text: true },
          { label: c.difficulty, value: (row) => row.difficulty },
          {
            label: t.points,
            value: (row) => (full && row.fields && !row.container
              ? <Adjuster list="spells" row={row} field="points" value={Number(row.fields.points)} />
              : row.points),
          },
        ]}
      />
    )])
  }
  if (full || sheet.carried.length + sheet.other.length) {
    sections.push(['equipment', t.equipment, (
      <>
        <EquipmentTable list="carried" rows={sheet.carried} caption={`${t.carried} (${sheet.carriedWeight}, $${sheet.carriedValue})`} />
        <EquipmentTable list="other" rows={sheet.other} caption={`${t.other} ($${sheet.otherValue})`} />
      </>
    )])
  }
  if (sheet.reactions.length + sheet.conditionalModifiers.length) {
    sections.push(['modifiers', t.reactions, (
      <div className="columns">
        <Modifiers caption={t.reactions} rows={sheet.reactions} />
        <Modifiers caption={t.conditional} rows={sheet.conditionalModifiers} />
      </div>
    )])
  }
  if (full || sheet.notes.length) {
    sections.push(['notes', t.notes, <Notes sheet={sheet} />])
  }
  const { profile } = sheet
  return (
    <main className="sheet">
      <div className="heading">
        {profile.portrait && <img src={profile.portrait} alt="" className="portrait" />}
        <div className="grow">
          <h1>{profile.name || t.unnamed}</h1>
          <p className="muted">
            {[profile.title, profile.player, `${t.points} ${sheet.points.total}`].filter(Boolean).join(' · ')}
          </p>
        </div>
        {full && <button type="button" onClick={() => open({ type: 'template' })}>{t.template.use}</button>}
        <button type="button" onClick={() => open({ type: 'calculators' })}>{t.calculators.title}</button>
        <button type="button" onClick={() => open({ type: 'export' })}>{t.export.title}</button>
      </div>
      <div className="toolbar">
        <nav className="sections" aria-label={profile.name || t.unnamed}>
          {sections.map(([id, label]) => <a key={id} href={`#${id}`}>{label}</a>)}
        </nav>
        {tools}
      </div>
      {sections.map(([id, label, content]) => <section key={id} id={id} aria-label={label}>{content}</section>)}
    </main>
  )
}

/** A list of items, with buttons to add to it while everything can be edited. */
/** Turns the bonuses on that only apply while they are, for an item that has some. */
function Switch({ list, row }: { list: ListName; row: Item }) {
  const { editor } = useEditing()
  if (row.fields?.switchedOn === undefined) return null
  return (
    <label className="equip">
      <input
        type="checkbox"
        checked={row.fields.switchedOn === true}
        onChange={(event) => editor.send({ op: 'edit', list, id: row.id, fields: { switchedOn: event.target.checked } })}
        aria-label={`${t.fields.switchedOn}: ${row.name}`}
      />
      {t.fields.switchedOn}
    </label>
  )
}

function ItemList<T extends Item>(props: Parameters<typeof ItemTable<T>>[0]) {
  const { list, extra } = props
  return (
    <>
      {props.rows.length > 0 && <ItemTable {...props} extra={(row) => <>{extra?.(row)}<Switch list={list} row={row} /></>} />}
      <AddButtons list={props.list} groupLabel={groupLabel(props.list)} />
    </>
  )
}

function Adjuster(props: { list: ListName; row: Item; field: string; value: number; maximum?: number; children?: ReactNode }) {
  const { list, row, field, value, maximum, children } = props
  return (
    <Stepper
      label={`${t.fields[field]}, ${row.name}`}
      edit={{ op: 'adjust', list, id: row.id, field, delta: 0 }}
      value={value}
      minimum={0}
      maximum={maximum}
    >
      {children}
    </Stepper>
  )
}

function Overview({ sheet }: { sheet: Sheet }) {
  const { full, open } = useEditing()
  const c = t.cols
  const { profile, points, lift } = sheet
  return (
    <>
      <div className="pools">
        {sheet.pools.map((pool) => <Pool key={pool.id} pool={pool} />)}
      </div>
      <div className="columns">
        <Attributes caption={t.attributes} rows={sheet.primary} />
        <div>
          <Attributes caption={t.secondary} rows={sheet.secondary} />
          <Facts caption={t.basicDamage} facts={[[t.thrust, sheet.thrust], [t.swing, sheet.swing]]} />
        </div>
        <Table
          caption={t.encumbrance}
          rows={sheet.encumbrance}
          rowKey={(row) => row.level}
          rowClass={(row) => (row.current ? 'current' : '')}
          first={{ label: c.level, value: (row) => t.encumbranceLevels[row.level] }}
          columns={[
            { label: c.maxLoad, value: (row) => row.maxLoad },
            { label: c.move, value: (row) => row.move },
            { label: c.dodge, value: (row) => row.dodge },
          ]}
        />
        <Table
          caption={sheet.body.name || t.body}
          rows={sheet.body.locations}
          rowKey={(_, index) => index}
          first={{
            label: c.where,
            value: (row) => <span style={{ paddingInlineStart: `${row.depth * 1.1}rem` }}>{row.where}</span>,
          }}
          columns={[
            { label: c.roll, value: (row) => row.roll },
            { label: c.penalty, value: (row) => row.penalty },
            { label: c.dr, value: (row) => <b title={row.notes}>{row.dr}</b> },
          ]}
        />
        <Facts
          caption={t.points}
          facts={(Object.keys(t.pointsBreakdown) as (keyof typeof t.pointsBreakdown)[])
            .filter((key) => key !== 'ancestry' || points.ancestry !== '0')
            .map((key) => [t.pointsBreakdown[key], points[key]])}
        />
        <Facts
          caption={t.lift}
          facts={(Object.keys(t.liftLabels) as (keyof typeof t.liftLabels)[]).map((key) => [t.liftLabels[key], lift[key]])}
        />
        <Facts
          caption={t.profile}
          facts={(Object.keys(t.profileLabels) as (keyof typeof t.profileLabels)[])
            .map((key): [string, string] => [t.profileLabels[key], String(profile[key])])
            .filter(([, value]) => value)}
        />
        {full && (
          <div>
            <div className="actions add">
              <button type="button" onClick={() => open({ type: 'profile' })}>{t.editProfile}</button>
              <button type="button" onClick={() => open({ type: 'points' })}>{t.addPoints}</button>
            </div>
            <Facts
              caption={t.pointsRecord}
              facts={sheet.pointsRecord.map(({ when, points, reason }) => [
                [dateFormat.format(new Date(when)), reason].filter(Boolean).join(' · '), points,
              ])}
            />
          </div>
        )}
      </div>
    </>
  )
}

function Attributes({ caption, rows }: { caption: string; rows: Attribute[] }) {
  const { editor, full } = useEditing()
  if (!rows.length) return null
  return (
    <table className="compact">
      <caption>{caption}</caption>
      <tbody>
        {rows.map((row) => (
          <tr key={row.id}>
            <th scope="row" className="text">
              {row.name}{row.fullName && row.fullName !== row.name && <span className="muted"> {row.fullName}</span>}
            </th>
            <td>
              {full && !row.fixed ? (
                <>
                  {row.current !== row.maximum && <>{row.current} {t.outOf} </>}
                  <QuickField
                    label={row.fullName || row.name}
                    value={row.maximum}
                    onSave={(value) => editor.send({ op: 'attribute', id: row.id, value })}
                  />
                </>
              ) : <><b>{row.current}</b>{row.current !== row.maximum && ` ${t.outOf} ${row.maximum}`}</>}
            </td>
            <td className="muted">[{row.points}]</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Facts({ caption, facts }: { caption: string; facts: [label: string, value: string][] }) {
  return (
    <table className="compact">
      <caption>{caption}</caption>
      <tbody>
        {facts.map(([label, value], index) => (
          <tr key={index}>
            <th scope="row" className="text">{label}</th>
            <td>{value}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Weapons({ sheet }: { sheet: Sheet }) {
  const c = t.cols
  const first = {
    label: c.name,
    value: (row: Weapon) => (
      <>
        <span className="name">{row.name}</span>
        {row.notes && <p>{row.notes}</p>}
      </>
    ),
  }
  const shared = [
    { label: c.usage, value: (row: Weapon) => row.usage, text: true },
    { label: c.level, value: (row: Weapon) => <b>{row.level}</b> },
    { label: c.damage, value: (row: Weapon) => <b>{row.damage}</b>, text: true },
  ]
  return (
    <>
      {sheet.melee.length > 0 && (
        <Table
          caption={t.melee}
          rows={sheet.melee}
          rowKey={(_, index) => index}
          first={first}
          columns={[
            ...shared,
            { label: c.reach, value: (row) => row.reach },
            { label: c.parry, value: (row) => row.parry },
            { label: c.block, value: (row) => row.block },
            { label: c.st, value: (row) => row.strength },
          ]}
        />
      )}
      {sheet.ranged.length > 0 && (
        <Table
          caption={t.ranged}
          rows={sheet.ranged}
          rowKey={(_, index) => index}
          first={first}
          columns={[
            ...shared,
            { label: c.accuracy, value: (row) => row.accuracy },
            { label: c.range, value: (row) => row.range },
            { label: c.rof, value: (row) => row.rateOfFire },
            { label: c.shots, value: (row) => row.shots },
            { label: c.recoil, value: (row) => row.recoil },
            { label: c.bulk, value: (row) => row.bulk },
            { label: c.st, value: (row) => row.strength },
          ]}
        />
      )}
    </>
  )
}

/** Loot, which is kept as a character that only has equipment and notes. */
export function LootView({ sheet, tools }: { sheet: Sheet; tools: ReactNode }) {
  const { full, readOnly, open } = useEditing()
  const { name, title, organization } = sheet.profile
  return (
    <main className="sheet">
      <div className="heading">
        <div className="grow">
          <h1>{name || t.unnamed}</h1>
          <p className="muted">{[title, organization].filter(Boolean).join(' · ')}</p>
        </div>
        {full && <button type="button" onClick={() => open({ type: 'loot' })}>{t.loot.details}</button>}
      </div>
      {!readOnly && <div className="toolbar"><div className="sections" />{tools}</div>}
      <section id="equipment" aria-label={t.equipment}>
        {sheet.other.length > 0 && readOnly && <p className="muted">{t.loot.takeHint}</p>}
        <EquipmentTable
          list="other"
          rows={sheet.other}
          caption={`${t.equipment} ($${sheet.otherValue})`}
          extra={(row) => (
            <button type="button" className="give" onClick={() => open({ type: 'transfer', list: 'other', id: row.id })}>
              {readOnly ? t.loot.take : t.loot.transfer}
            </button>
          )}
        />
        {!sheet.other.length && !full && <p>{t.loot.empty}</p>}
      </section>
      {(full || sheet.notes.length > 0) && <section id="notes" aria-label={t.notes}><Notes sheet={sheet} /></section>}
    </main>
  )
}

function EquipmentTable(props: {
  list: 'carried' | 'other'
  rows: Equipment[]
  caption: string
  extra?: (row: Equipment) => ReactNode
}) {
  const { list, rows, caption } = props
  const { editor, full } = useEditing()
  const c = t.cols
  return (
    <ItemList
      list={list}
      caption={caption}
      rows={rows}
      extra={props.extra ?? ((row) => list === 'carried' && (
        <label className="equip">
          <input
            type="checkbox"
            checked={row.fields?.equipped === true}
            onChange={(event) => (
              editor.send({ op: 'edit', list, id: row.id, fields: { equipped: event.target.checked } }))}
            aria-label={`${t.equipped}: ${row.name}`}
          />
          {t.equipped}
        </label>
      ))}
      columns={[
        {
          label: c.quantity,
          value: (row) => (full && row.fields?.quantity !== undefined
            ? <Adjuster list={list} row={row} field="quantity" value={Number(row.fields.quantity)} />
            : row.quantity),
        },
        {
          label: c.uses,
          value: (row) => row.maxUses > 0 && (
            <Uses list={list} row={row} />
          ),
        },
        { label: c.weight, value: (row) => row.weight },
        { label: c.totalWeight, value: (row) => row.extendedWeight },
        { label: c.cost, value: (row) => row.cost },
        { label: c.totalCost, value: (row) => row.extendedCost },
        { label: c.tl, value: (row) => row.techLevel },
        { label: c.lc, value: (row) => row.legalityClass },
      ]}
    />
  )
}

function Uses({ list, row }: { list: 'carried' | 'other'; row: Equipment }) {
  const { editor, readOnly } = useEditing()
  if (readOnly) return `${row.uses}/${row.maxUses}`
  const uses = editor.expected({ op: 'adjust', list, id: row.id, field: 'uses', delta: 0 }, row.uses)
  return (
    <Adjuster list={list} row={row} field="uses" value={row.uses} maximum={row.maxUses}>
      <span>{uses}/{row.maxUses}</span>
    </Adjuster>
  )
}

function Modifiers({ caption, rows }: { caption: string; rows: Modifier[] }) {
  if (!rows.length) return null
  return (
    <table className="compact">
      <caption>{caption}</caption>
      <tbody>
        {rows.map((row, index) => (
          <tr key={index}>
            <th scope="row" className="text">
              {row.group && <span className="muted">{row.group}: </span>}
              {row.situation}
              <p>{row.sources.join(', ')}</p>
            </th>
            <td><b>{row.total}</b></td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

function Notes({ sheet }: { sheet: Sheet }) {
  const { full } = useEditing()
  return (
    <>
      <h2>{t.notes}</h2>
      {sheet.notes.map((note) => (
        <div key={note.id} className="note" style={{ marginInlineStart: `${note.depth * 1.1}rem` }}>
          {full && <ItemName list="notes" row={{ ...note, name: t.edit }} />}
          <Markdown>{note.name}</Markdown>
          {note.pageRef && <p className="muted">{note.pageRef}</p>}
        </div>
      ))}
      <AddButtons list="notes" groupLabel={t.addGroup} />
    </>
  )
}
