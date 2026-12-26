import type { ReactNode } from 'react'
import Markdown from 'react-markdown'
import { ItemTable, Table } from './Table'
import { t } from './strings'
import type { Attribute, Equipment, Modifier, Sheet, Weapon } from './types'

export function SheetView({ sheet, fileURL }: { sheet: Sheet; fileURL: string }) {
  const c = t.cols
  const sections: [id: string, label: string, content: ReactNode][] = [
    ['overview', t.overview, <Overview sheet={sheet} />],
  ]
  if (sheet.melee.length + sheet.ranged.length) {
    sections.push(['weapons', t.weapons, <Weapons sheet={sheet} />])
  }
  if (sheet.traits.length) {
    sections.push(['traits', t.traits, (
      <ItemTable
        caption={t.traits}
        rows={sheet.traits}
        rowClass={(row) => (row.disabled ? 'disabled' : '')}
        extra={(row) => (
          <>
            {row.disabled && <span className="tag">{t.disabled}</span>}
            {row.userNotes && <p>{row.userNotes}</p>}
          </>
        )}
        columns={[{ label: t.points, value: (row) => row.points }]}
      />
    )])
  }
  if (sheet.skills.length) {
    sections.push(['skills', t.skills, (
      <ItemTable
        caption={t.skills}
        rows={sheet.skills}
        columns={[
          { label: c.level, value: (row) => row.level && <b>{row.level}</b> },
          { label: c.relative, value: (row) => row.relativeLevel },
          { label: c.difficulty, value: (row) => row.difficulty },
          { label: t.points, value: (row) => row.points },
        ]}
      />
    )])
  }
  if (sheet.spells.length) {
    sections.push(['spells', t.spells, (
      <ItemTable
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
          { label: t.points, value: (row) => row.points },
        ]}
      />
    )])
  }
  if (sheet.carried.length + sheet.other.length) {
    sections.push(['equipment', t.equipment, (
      <>
        <EquipmentTable rows={sheet.carried} caption={`${t.carried} (${sheet.carriedWeight}, $${sheet.carriedValue})`} />
        <EquipmentTable rows={sheet.other} caption={`${t.other} ($${sheet.otherValue})`} />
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
  if (sheet.notes.length) {
    sections.push(['notes', t.notes, <Notes sheet={sheet} />])
  }
  const { profile, points } = sheet
  return (
    <main className="sheet">
      <div className="heading">
        {profile.portrait && <img src={profile.portrait} alt="" className="portrait" />}
        <div className="grow">
          <h1>{profile.name || t.unnamed}</h1>
          <p className="muted">
            {[profile.title, profile.player, `${t.points} ${points.total}`].filter(Boolean).join(' · ')}
          </p>
        </div>
        <a href={fileURL} download className="button">{t.download}</a>
      </div>
      <nav className="sections" aria-label={profile.name || t.unnamed}>
        {sections.map(([id, label]) => <a key={id} href={`#${id}`}>{label}</a>)}
      </nav>
      {sections.map(([id, label, content]) => <section key={id} id={id} aria-label={label}>{content}</section>)}
    </main>
  )
}

function Overview({ sheet }: { sheet: Sheet }) {
  const c = t.cols
  const { profile, points, lift } = sheet
  return (
    <>
      <div className="pools">
        {sheet.pools.map((pool) => (
          <div key={pool.id} className="pool" title={pool.stateTip}>
            <span>{pool.fullName || pool.name}</span>
            <b>{pool.current}</b>
            <span>{t.outOf} {pool.maximum}</span>
            {pool.state && <em>{pool.state}</em>}
          </div>
        ))}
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
      </div>
    </>
  )
}

function Attributes({ caption, rows }: { caption: string; rows: Attribute[] }) {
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
            <td><b>{row.current}</b>{row.current !== row.maximum && ` ${t.outOf} ${row.maximum}`}</td>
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
        {facts.map(([label, value]) => (
          <tr key={label}>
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

function EquipmentTable({ rows, caption }: { rows: Equipment[]; caption: string }) {
  const c = t.cols
  if (!rows.length) return null
  return (
    <ItemTable
      caption={caption}
      rows={rows}
      extra={(row) => row.equipped && <span className="tag">{t.equipped}</span>}
      columns={[
        { label: c.quantity, value: (row) => row.quantity },
        { label: c.uses, value: (row) => (row.maxUses ? `${row.uses}/${row.maxUses}` : '') },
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
  return (
    <>
      <h2>{t.notes}</h2>
      {sheet.notes.map((note) => (
        <div key={note.id} className="note" style={{ marginInlineStart: `${note.depth * 1.1}rem` }}>
          <Markdown>{note.name}</Markdown>
          {note.pageRef && <p className="muted">{note.pageRef}</p>}
        </div>
      ))}
    </>
  )
}
