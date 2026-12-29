import type { ComponentPropsWithoutRef, ReactNode } from 'react'
import { Button } from './Button'

type Props = Omit<ComponentPropsWithoutRef<'button'>, 'children' | 'title'> & {
  before?: ReactNode
  title: ReactNode
  description?: ReactNode
  after?: ReactNode
}

export function ListItem({ before, title, description, after, ...props }: Props) {
  return <Button variant="row" {...props}>
    {before}
    <span className="row-label">
      <bdi>{title}</bdi>
      {description && <small>{description}</small>}
    </span>
    {after && <span className="row-end">{after}</span>}
  </Button>
}

export function Island({ children }: { children: ReactNode }) {
  return <div className="island">{children}</div>
}
