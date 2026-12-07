import {cleanup, fireEvent, render, screen, waitFor} from '@testing-library/react'
import {afterEach, expect, it, vi} from 'vitest'
import type {GooseAdminApi} from '@gooseforum/client'
import {TemplatesPage} from './templates-page'

afterEach(cleanup)

it('previews inline HTML changes before explicit publication', async () => {
  const entry = {id: 'activation', group: 'email', name: 'Activation', default: 'builtin', body: '', expressions: [], revision: 3}
  const previewTemplate = vi.fn(async (_id: string, source: string, lang: string) => source + lang)
  const saveTemplate = vi.fn(async () => ({body: "edited", revision: 4, updatedAt: 1}))
  const settings = {templates: async () => [entry], previewTemplate, saveTemplate}
  render(<TemplatesPage locale="zh" api={{settings} as unknown as GooseAdminApi}/>)
  const input = await screen.findByLabelText(/HTML/)
  expect((input as HTMLTextAreaElement).value).toBe('builtin')
  fireEvent.change(input, {target: {value: 'edited'}})
  const frame = await screen.findByTitle('预览')
  await waitFor(() => expect(frame.getAttribute('srcdoc')).toContain('editedzh'))
  expect(frame.getAttribute('sandbox')).toBe('')
  expect(saveTemplate).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', {name: '保存'}))
  await waitFor(() => expect(saveTemplate).toHaveBeenCalledWith('activation','edited',3,false))
  expect(await screen.findByRole('button', {name: '恢复默认模板'})).toBeTruthy()
  expect(screen.getByRole<HTMLButtonElement>('button', {name: '保存'}).disabled).toBe(true)
})
