package raft

import (
	"context"

	"kvserver-demo/internal/core"
)

func (r *Raft) RequestVote(ctx context.Context, args core.RequestVoteArgs) (core.RequestVoteReply, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reply := core.RequestVoteReply{Term: r.term}
	if err := r.checkLocked(ctx); err != nil {
		return reply, err
	}
	if args.Term < 0 || args.CandidateID < 0 || args.CandidateID >= NodeCount || args.LastLogIndex < 0 || args.LastLogTerm < 0 || args.LastLogTerm > args.Term {
		return reply, ErrInvalidRPC
	}
	if args.Term < r.term {
		return reply, nil
	}
	if args.Term > r.term {
		if err := r.followerLocked(args.Term); err != nil {
			return reply, err
		}
	}
	reply.Term = r.term
	upToDate := args.LastLogTerm > r.termAt(r.last()) || (args.LastLogTerm == r.termAt(r.last()) && args.LastLogIndex >= r.last())
	if (r.votedFor == -1 || r.votedFor == int(args.CandidateID)) && upToDate {
		r.votedFor = int(args.CandidateID)
		if err := r.persistLocked(); err != nil {
			return reply, err
		}
		r.resetElectionLocked()
		reply.VoteGranted = true
	}
	return reply, nil
}

func (r *Raft) voteWorker(id int) {
	defer r.wg.Done()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-r.voteWake[id]:
			r.mu.Lock()
			if r.stopped || r.role != core.Candidate {
				r.mu.Unlock()
				continue
			}
			args := core.RequestVoteArgs{Term: r.term, CandidateID: r.id, LastLogIndex: r.last(), LastLogTerm: r.termAt(r.last())}
			r.mu.Unlock()
			ctx, cancel := context.WithTimeout(r.ctx, rpcTimeout)
			reply, err := r.peers[id].RequestVote(ctx, args)
			cancel()
			r.mu.Lock()
			if !r.stopped && err == nil {
				if reply.Term > r.term {
					_ = r.followerLocked(reply.Term)
				} else if r.role == core.Candidate && r.term == args.Term && reply.Term == args.Term && reply.VoteGranted {
					r.votes[id] = true
					count := 0
					for _, voted := range r.votes {
						if voted {
							count++
						}
					}
					if count > NodeCount/2 {
						r.leaderLocked()
					}
				}
			}
			r.mu.Unlock()
		}
	}
}

// Election-stage heartbeats; log replication is added in step 02.2.
func (r *Raft) AppendEntries(ctx context.Context, args core.AppendEntriesArgs) (core.AppendEntriesReply, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reply := core.AppendEntriesReply{Term: r.term, ConflictTerm: -1, ConflictIndex: r.last() + 1}
	if err := r.checkLocked(ctx); err != nil {
		return reply, err
	}
	if len(args.Entries) != 0 {
		return reply, ErrUnsupported
	}
	if args.Term < 0 || args.LeaderID < 0 || args.LeaderID >= NodeCount || args.PrevLogIndex < 0 || args.PrevLogTerm < 0 {
		return reply, ErrInvalidRPC
	}
	if args.Term < r.term {
		return reply, nil
	}
	if err := r.followerLocked(args.Term); err != nil {
		return reply, err
	}
	r.resetElectionLocked()
	reply.Term = r.term
	if args.PrevLogIndex < r.base() {
		reply.ConflictIndex = r.base() + 1
		return reply, nil
	}
	if args.PrevLogIndex > r.last() {
		return reply, nil
	}
	if r.termAt(args.PrevLogIndex) != args.PrevLogTerm {
		reply.ConflictTerm = r.termAt(args.PrevLogIndex)
		reply.ConflictIndex = args.PrevLogIndex
		for reply.ConflictIndex > r.base() && r.termAt(reply.ConflictIndex-1) == reply.ConflictTerm {
			reply.ConflictIndex--
		}
		return reply, nil
	}
	reply.Success = true
	return reply, nil
}

func (r *Raft) replicationWorker(id int) {
	defer r.wg.Done()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-r.replicateWake[id]:
			r.mu.Lock()
			if r.stopped || r.role != core.Leader {
				r.mu.Unlock()
				continue
			}
			args := core.AppendEntriesArgs{Term: r.term, LeaderID: r.id, PrevLogIndex: r.last(), PrevLogTerm: r.termAt(r.last())}
			r.mu.Unlock()
			ctx, cancel := context.WithTimeout(r.ctx, rpcTimeout)
			reply, err := r.peers[id].AppendEntries(ctx, args)
			cancel()
			r.mu.Lock()
			if !r.stopped && err == nil && reply.Term > r.term {
				_ = r.followerLocked(reply.Term)
			}
			r.mu.Unlock()
		}
	}
}

func (r *Raft) InstallSnapshot(ctx context.Context, args core.InstallSnapshotArgs) (core.InstallSnapshotReply, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reply := core.InstallSnapshotReply{Term: r.term}
	if err := r.checkLocked(ctx); err != nil {
		return reply, err
	}
	return reply, ErrUnsupported
}
