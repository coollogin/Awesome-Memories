import React from 'react'
import styled from 'styled-components'

const CheckboxLabelWrapper = styled.label`
  & input[type='checkbox'] {
    appearance: none;
    outline: none;
  }

  & input[type='checkbox'] + span {
    cursor: pointer;
  }

  & input[type='checkbox'] + span::before {
    content: '';
    background-repeat: no-repeat;
    background-position: center;
    width: 14px;
    height: 14px;
    background-color: #ffffff;
    border: 1px solid #d1d5db;
    display: inline-block;
    border-radius: 4px;
    cursor: pointer;
    margin-right: 8px;
    margin-bottom: -2px;
  }

  & input[type='checkbox']:checked + span::before {
    background-color: #2563eb;
    border-color: #2563eb;
    background-image: url("data:image/svg+xml,%3C%3Fxml version='1.0' encoding='UTF-8'%3F%3E%3Csvg width='8px' height='5px' viewBox='0 0 7 4' version='1.1' xmlns='http://www.w3.org/2000/svg'%3E%3Cg stroke='none' stroke-width='1.5' fill='none' fill-rule='evenodd'%3E%3Cpolyline stroke='white' points='1 1.93487039 2.77174339 3.70661378 6.47835718 2.27373675e-13'%3E%3C/polyline%3E%3C/g%3E%3C/svg%3E");
  }

  & input[type='checkbox']:focus-visible + span::before {
    outline: 2px solid #60a5fa;
    outline-offset: 2px;
    border-color: #2563eb;
  }

  & input[type='checkbox']:disabled + span::before {
    border-color: #d1d5db;
    background-color: #f3f4f6;
    cursor: not-allowed;
  }

  & input[type='checkbox']:disabled:checked + span::before {
    background-color: #9ca3af;
    border-color: #9ca3af;
    background-image: url("data:image/svg+xml,%3C%3Fxml version='1.0' encoding='UTF-8'%3F%3E%3Csvg width='8px' height='5px' viewBox='0 0 7 4' version='1.1' xmlns='http://www.w3.org/2000/svg'%3E%3Cg stroke='none' stroke-width='1.5' fill='none' fill-rule='evenodd'%3E%3Cpolyline stroke='white' points='1 1.93487039 2.77174339 3.70661378 6.47835718 2.27373675e-13'%3E%3C/polyline%3E%3C/g%3E%3C/svg%3E");
  }

  & input[type='checkbox']:disabled + span {
    color: #9ca3af;
    cursor: not-allowed;
  }

  .dark & input[type='checkbox'] + span::before {
    background-color: #383e46;
    border-color: #4a515a;
  }

  .dark & input[type='checkbox']:checked + span::before {
    background-color: #2563eb;
    border-color: #2563eb;
  }

  .dark & input[type='checkbox']:disabled + span::before {
    background-color: #2b3036;
    border-color: #3b3b3b;
  }

  .dark & input[type='checkbox']:disabled:checked + span::before {
    background-color: #4a515a;
    border-color: #4a515a;
  }
`

type CheckboxProps = React.InputHTMLAttributes<HTMLInputElement> & {
  label: string
  className?: string
}

const Checkbox = ({ label, className, ...props }: CheckboxProps) => {
  return (
    <CheckboxLabelWrapper className={className}>
      <input type="checkbox" {...props} />
      <span>{label}</span>
    </CheckboxLabelWrapper>
  )
}

export default Checkbox
