import { afterEach, describe, expect, it } from 'vitest'
import { cleanup, render, screen } from '@testing-library/react'
import { FormActions } from './form-actions'
import { Button } from './button'

afterEach(() => cleanup())

describe('FormActions', () => {
  // Every field above is a full-width control, so a 72px button at the left edge
  // reads as one more field rather than the end of the form.
  it('手机上按钮整宽堆叠，桌面上并排', () => {
    render(
      <FormActions>
        <Button type="submit">保存</Button>
        <Button type="button" variant="outline">取消</Button>
      </FormActions>,
    )
    const row = screen.getByRole('button', { name: '保存' }).parentElement!
    expect(row.className).toContain('max-md:flex-col')
    expect(row.className).toContain('max-md:[&>*]:w-full')
    // Not reversed: keyboard order and reading order have to agree with the eye.
    expect(row.children[0]).toHaveTextContent('保存')
  })
})
