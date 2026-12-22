if (.networks // [] | length) > 0 then
  .networks |= (map({(.id): del(.id)}) | add)
else
  del(.networks)
end
