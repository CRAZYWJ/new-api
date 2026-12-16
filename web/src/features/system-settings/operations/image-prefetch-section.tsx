/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import * as z from 'zod'

import {
  Form,
  FormControl,
  FormDescription,
  FormField,
  FormItem,
  FormLabel,
  FormMessage,
} from '@/components/ui/form'
import { Textarea } from '@/components/ui/textarea'

import {
  SettingsForm,
  SettingsFormGrid,
} from '../components/settings-form-layout'
import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useResetForm } from '../hooks/use-reset-form'
import { useUpdateOption } from '../hooks/use-update-option'

const imagePrefetchSchema = z.object({
  ImagePrefetchHostSuffixes: z.string(),
})

type ImagePrefetchFormValues = z.infer<typeof imagePrefetchSchema>

type ImagePrefetchSectionProps = {
  defaultValues: ImagePrefetchFormValues
}

export function ImagePrefetchSection({
  defaultValues,
}: ImagePrefetchSectionProps) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()

  const form = useForm<ImagePrefetchFormValues>({
    resolver: zodResolver(imagePrefetchSchema),
    defaultValues,
  })

  useResetForm(form, defaultValues)

  const onSubmit = async (data: ImagePrefetchFormValues) => {
    const updates = Object.entries(data).filter(
      ([key, value]) =>
        value.trim() !== defaultValues[key as keyof ImagePrefetchFormValues]
    )
    for (const [key, value] of updates) {
      await updateOption.mutateAsync({ key, value: value.trim() })
    }
  }

  return (
    <SettingsSection title={t('Image Prefetch')}>
      <Form {...form}>
        <SettingsForm onSubmit={form.handleSubmit(onSubmit)}>
          <SettingsPageFormActions
            onSave={form.handleSubmit(onSubmit)}
            isSaving={updateOption.isPending}
          />
          <SettingsFormGrid>
            <FormField
              control={form.control}
              name='ImagePrefetchHostSuffixes'
              render={({ field }) => (
                <FormItem>
                  <FormLabel>{t('Image prefetch host suffixes')}</FormLabel>
                  <FormControl>
                    <Textarea
                      rows={3}
                      placeholder='aac.tech,aac.com'
                      {...field}
                    />
                  </FormControl>
                  <FormDescription>
                    {t(
                      'Comma-separated host suffixes. External channels fetch images from these hosts and convert them to base64 before forwarding upstream, because external models cannot reach internal image URLs. Leave empty to disable. Changes apply within 60 seconds.'
                    )}
                  </FormDescription>
                  <FormMessage />
                </FormItem>
              )}
            />
          </SettingsFormGrid>
        </SettingsForm>
      </Form>
    </SettingsSection>
  )
}
