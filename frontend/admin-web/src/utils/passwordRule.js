import { T } from '@/utils/i18n'
import { passwordLengthError } from './passwordLength'

export const passwordRule = {
  required: true,
  trigger: 'blur',
  validator(_rule, value, callback) {
    const error = passwordLengthError(value)
    callback(error ? new Error(T(error)) : undefined)
  },
}
